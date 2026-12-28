import { launchBrowser } from "./browser.mjs";
import {createServer} from 'vite';
import assert from 'node:assert/strict';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const base=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
const harness=`/** @jsxImportSource preact */
import {render} from 'preact';import {useState} from 'preact/hooks';
import {Assistant,automaticSourceBudget} from '/ai.tsx';import {DocumentIndex} from '/document-search.ts';
const books=Array.from({length:105},(_,i)=>({ID:'book-'+i,Name:'book-'+i,Title:i===104?'Emergency wound handbook':'Collection '+i,Description:'',Language:'en',Format:'',File:'fixture.zim',Size:1000,Articles:1,Category:'wikipedia'}));window.budget=automaticSourceBudget(books,'wound',['book-99']).map(x=>x.ID);const index=new DocumentIndex();function Demo(){const[input,setInput]=useState('');return <Assistant session="fixture" packages={books} books={books} index={index} reader={true} open={()=>{}} t={(_,en)=>en} input={input} setInput={setInput} classic={()=>{}} scope={new URLSearchParams(location.search).get("scope")||""} filter={()=>{}}>{()=>null}</Assistant>;}render(<Demo/>,document.getElementById('root'));`;
const server=await createServer({configFile:false,root:base+'/web',plugins:[{name:'empty-answer-fixture',resolveId(id){if(id==='/fixture.tsx')return id},load(id){if(id==='/fixture.tsx')return harness}}],server:{host:'127.0.0.1',port:0,watch:null,hmr:false},logLevel:'error'});
await server.listen();const origin=server.resolvedUrls.local[0];const browser=await launchBrowser();
const question='Explain how rainbows form.';
const info={Supported:true,System:'linux / amd64',Memory:8200000000,Available:5840000000,Writable:true,Automatic:false,Active:'ai-qwen-35-08b',Model:'ai-qwen-35-08b',Personal:false,Vulkan:false,DisableSystemFacts:true,DisableReaderTools:true,Calculator:'off',Files:[{ID:'model',Name:'ai-qwen-35-08b',Title:'Qwen3.5 0.8B',Ready:true,Queued:false,Size:532000000}],Packages:[]};
const cases=[
 {name:'probe',q:'test',sources:false},
 {name:'probe with ambiguous medical classification',q:'test',medical:true,sources:false},
 {name:'normalized contact question',q:'  Werkt   dit?! ',medical:true,sources:false},
 {name:'probe with failed classification',q:'TEST?!',policyError:true,sources:false},
 {name:'mixed clinical probe is not exempt',q:'test my wound',medical:true,sources:true,count:8},
 {name:'explicitly scoped probe is not exempt',q:'test',scope:'book-104',medical:true,sources:true,count:1},
 {name:'greeting',q:'Hello!',sources:false},
 {name:'general factual question',q:'Explain how rainbows form.',sources:true,count:8},
 {name:'explicit source intent',q:'According to my sources, explain rainbows.',sources:true,count:105},
 {name:'explicit library mode',q:'Explain rainbows.',mode:'library',sources:true,count:105},
 {name:'selected source',q:'Explain rainbows.',scope:'book-104',sources:true,count:1},
 {name:'medical policy',q:'How should a wound be treated?',medical:true,sources:true,count:8},
 {name:'medical native fallback',q:'How should a wound be treated?',medical:true,sources:true,count:8,native:true},
 {name:'medical policy unavailable',q:'Explain this symptom.',policyError:true,sources:true,count:8},
];
try{for(const scenario of cases){const page=await browser.newPage();page.setDefaultTimeout(10000);const calls=[],errors=[];page.on('pageerror',e=>errors.push(e.message));await page.route('**/*',async r=>{
 const url=new URL(r.request().url());if(!r.request().url().startsWith(origin))return r.abort();
 if(url.pathname==='/fixture')return r.fulfill({contentType:'text/html',body:'<div id="root"></div><script type="module" src="/fixture.tsx"></script>'});
 if(!url.pathname.startsWith('/api/'))return r.continue();
 const body=JSON.parse(r.request().postData()||'null');calls.push({path:url.pathname,body});let reply={};
 switch(url.pathname){
 case'/api/ai':reply=info;break;case'/api/chats':reply=[];break;
 case'/api/answer-policy':if(scenario.policyError)return r.fulfill({status:500,body:'unavailable'});reply={Medical:!!scenario.medical};break;
 case'/api/ai-index/status':reply={Supported:!scenario.native,QueryLanguage:'en',Sources:Array.from({length:105},(_,i)=>({ID:'book-'+i,State:'complete',Indexed:1}))};break;
 case'/api/search-terms':reply={Terms:['rainbow']};break;
 case'/api/ai-index/search':reply={Hits:body.IDs.slice(0,6).map((id,i)=>({ID:id,Path:'rainbow-'+i,Title:'Source '+i,Text:'This passage explains rainbows.',Score:0.9})),Covered:body.IDs};break;
 case'/api/wiki/search':reply={Hits:[]};break;
 case'/api/passage-relevance':reply={Indices:body.Sources.map((_,i)=>i)};break;
 case'/api/ask':return r.fulfill({contentType:'application/x-ndjson',body:JSON.stringify({answer:'A visible fixture answer.'})+'\n'});
 }return r.fulfill({contentType:'application/json',body:JSON.stringify(reply)});
 });
 await page.goto(origin+'fixture'+(scenario.scope?'?scope='+scenario.scope:''));
 await page.getByRole('combobox',{name:'Answer mode'}).selectOption(scenario.mode||'auto');
 assert.deepEqual(await page.evaluate(()=>window.budget.slice(0,2)),['book-99','book-104'],'prior conversation and matching metadata must lead the budget');
 const field=page.getByRole('textbox',{name:'Question',exact:true});await field.fill(scenario.q);await field.press('Enter');
 await page.getByText('A visible fixture answer.',{exact:true}).waitFor();
 const indexCalls=calls.filter(c=>c.path==='/api/ai-index/search');
 assert.equal(indexCalls.length,scenario.sources&&!scenario.native?1:0,scenario.name);
 if(scenario.native){assert.equal(calls.filter(c=>c.path==='/api/wiki/search').length,8,'implicit fallback must not scan all105 collections');assert.equal(new Set(calls.filter(c=>c.path==='/api/wiki/search').map(c=>c.body.ID)).size,8);}
 if(scenario.sources&&!scenario.native){assert.equal(indexCalls[0].body.IDs.length,scenario.count);assert.equal(calls.filter(c=>c.path==='/api/passage-relevance').length,1);assert(calls.filter(c=>c.path==='/api/passage-relevance').every(c=>c.body.Sources.length<=6));}
 else if(!scenario.native){assert.equal(calls.filter(c=>/search-terms|ai-index|passage-relevance|wiki\/search/.test(c.path)).length,0,'conversation must not run a retrieval pipeline');}
 assert.equal(calls.filter(c=>c.path==='/api/answer-policy').length,1,'medical policy must still run');assert.equal(calls.filter(c=>c.path==='/api/ask').length,1);assert.deepEqual(errors,[]);
 console.log('PASS '+scenario.name);await page.close();}}finally{await browser.close();await server.close();}
