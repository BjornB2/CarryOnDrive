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
// Simulated browser clock, real Assistant and fetch cancellation. No model runs.
try{for(const scenario of [{name:'20s source-free fallback',fallback:true},{name:'failed helper stop prevents overlapping inference',fallback:true,cancelError:true},{name:'medical has no general fallback',medical:true},{name:'explicit library has no general fallback',mode:'library'},{name:'parent Stop cancels bounded retrieval',stop:true}]){
 const page=await browser.newPage();page.setDefaultTimeout(10000);await page.clock.install();const calls=[],errors=[];page.on('pageerror',e=>errors.push(e.message));let releaseSource,releaseCancel;
 const sourceReady=new Promise(resolve=>releaseSource=resolve),cancelReady=new Promise(resolve=>releaseCancel=resolve);
 await page.route('**/*',async r=>{const url=new URL(r.request().url());if(!r.request().url().startsWith(origin))return r.abort();if(url.pathname==='/fixture')return r.fulfill({contentType:'text/html',body:'<div id="root"></div><script type="module" src="/fixture.tsx"></script>'});if(!url.pathname.startsWith('/api/'))return r.continue();const body=JSON.parse(r.request().postData()||'null');calls.push({path:url.pathname,body});let reply={};
 switch(url.pathname){case'/api/ai':reply=info;break;case'/api/chats':reply=[];break;case'/api/answer-policy':reply={Medical:!!scenario.medical};break;
 case'/api/ai-index/status':reply={Supported:true,QueryLanguage:'en',Sources:Array.from({length:105},(_,i)=>({ID:'book-'+i,Indexed:1,State:'complete'}))};break;
 case'/api/search-terms':reply={Terms:['rainbow']};break;
 case'/api/ai-index/search':await sourceReady;reply={Hits:[{ID:body.IDs[0],Path:'article',Title:'Rainbow source',Text:'Light bends in water.',Score:0.9}],Covered:body.IDs};break;
 case'/api/passage-relevance':reply={Indices:[0]};break;
 case'/api/ai-cancel':await cancelReady;if(scenario.cancelError)return r.fulfill({status:409,body:'AI wordt nog gestopt'});reply=true;break;
 case'/api/ask':return r.fulfill({contentType:'application/x-ndjson',body:JSON.stringify({answer:'A deadline fixture answer.'})+'\n'});
 }try{return await r.fulfill({contentType:'application/json',body:JSON.stringify(reply)});}catch{return;}
 });
 await page.goto(origin+'fixture');await page.getByRole('combobox',{name:'Answer mode'}).selectOption(scenario.mode||'auto');const field=page.getByRole('textbox',{name:'Question',exact:true});await field.fill(scenario.medical?'How should a wound be treated?':'Explain how rainbows form.');
 // Keep wall-clock time spent on loopback requests out of the 19,999 + 1 ms assertion.
 await page.clock.pauseAt(new Date(Date.now()+60000));
 await field.press('Enter');
 while(!calls.some(c=>c.path==='/api/ai-index/search'))await new Promise(resolve=>setTimeout(resolve,10));
 if(scenario.stop){await page.getByRole('button',{name:'Stop',exact:true}).click();while(!calls.some(c=>c.path==='/api/ai-cancel'))await new Promise(resolve=>setTimeout(resolve,10));releaseCancel();releaseSource();await page.clock.runFor(25000);await page.waitForFunction(()=>document.querySelector('textarea[aria-label="Question"]')?.disabled===false);assert.equal(calls.filter(c=>c.path==='/api/ask').length,0,'parent cancellation must never start fallback inference');assert.equal(calls.filter(c=>c.path==='/api/ai-cancel').length,1);}
 else if(scenario.fallback){await page.clock.runFor(19999);assert.equal(calls.filter(c=>c.path==='/api/ai-cancel').length,0);assert.equal(calls.filter(c=>c.path==='/api/ask').length,0);await page.clock.runFor(1);while(!calls.some(c=>c.path==='/api/ai-cancel'))await new Promise(resolve=>setTimeout(resolve,10));assert.equal(calls.filter(c=>c.path==='/api/ask').length,0,'must confirm helper shutdown before answer');releaseCancel();releaseSource();if(scenario.cancelError){await page.getByText('AI could not respond. Try regular search or check your model in Settings.',{exact:true}).waitFor();assert.equal(calls.filter(c=>c.path==='/api/ask').length,0);assert.equal(await field.inputValue(),'Explain how rainbows form.');}else{await page.getByText('A deadline fixture answer.',{exact:true}).waitFor();await page.getByText('Local AI · no sources',{exact:true}).waitFor();const ask=calls.find(c=>c.path==='/api/ask');assert.deepEqual(ask.body.Sources,[]);}assert.equal(calls.filter(c=>c.path==='/api/passage-relevance').length,0,'aborted source request must not continue through relevance');}
 else{await page.clock.runFor(25000);assert.equal(calls.filter(c=>c.path==='/api/ai-cancel').length,0,'no general fallback for explicit or medical policy');assert.equal(calls.filter(c=>c.path==='/api/ask').length,0);releaseSource();await page.getByText('A deadline fixture answer.',{exact:true}).waitFor();assert.equal(calls.find(c=>c.path==='/api/ask').body.Sources.length,1);}
 assert.deepEqual(errors,[]);console.log('PASS '+scenario.name);await page.close();}}finally{await browser.close();await server.close();}
