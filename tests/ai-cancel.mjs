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
// No engine is started: delay the cancellation acknowledgement to exercise the
// real Assistant controller/finally race, then send another question.
try{for(const status of [200,409]){const page=await browser.newPage();page.setDefaultTimeout(10000);const errors=[];page.on('pageerror',e=>errors.push(e.message));let asks=0,cancels=0,acknowledge;
 const cancelled=new Promise(resolve=>acknowledge=resolve);
 await page.route('**/*',async r=>{const url=new URL(r.request().url());if(!r.request().url().startsWith(origin))return r.abort();if(url.pathname==='/fixture')return r.fulfill({contentType:'text/html',body:'<div id="root"></div><script type="module" src="/fixture.tsx"></script>'});if(!url.pathname.startsWith('/api/'))return r.continue();let reply={};
 switch(url.pathname){case'/api/ai':reply=info;break;case'/api/chats':reply=[];break;case'/api/answer-policy':reply={Medical:false};break;
 case'/api/ask':asks++;if(asks===1){await cancelled;try{return await r.fulfill({contentType:'application/x-ndjson',body:JSON.stringify({answer:'Obsolete answer.'})+'\n'});}catch{return;}}return r.fulfill({contentType:'application/x-ndjson',body:JSON.stringify({answer:'Second question answer.'})+'\n'});
 case'/api/ai-cancel':cancels++;assert.equal(r.request().method(),'POST');await cancelled;return r.fulfill({status,contentType:'application/json',body:status===200?'true':'"stop failed"'});
 }return r.fulfill({contentType:'application/json',body:JSON.stringify(reply)});});
 await page.goto(origin+'fixture');const field=page.getByRole('textbox',{name:'Question',exact:true});await field.fill('test');await field.press('Enter');await page.waitForFunction(()=>document.querySelector('button')!==null);await page.getByRole('button',{name:'Stop',exact:true}).click();
 await page.waitForTimeout(100);assert.equal(cancels,1,'fresh cancel request reaches backend after question abort');assert(await field.isDisabled(),'old question finally must not unlock while backend is stopping');assert(await page.getByRole('button',{name:'Stop',exact:true}).isDisabled());assert.equal(asks,1);
 acknowledge();await page.waitForFunction(()=>document.querySelector('textarea[aria-label="Question"]')?.disabled===false);assert.equal(await field.inputValue(),'test');assert.equal(await page.getByText('Obsolete answer.',{exact:true}).count(),0);
 if(status===409)await page.getByText('AI could not respond. Try regular search or check your model in Settings.',{exact:true}).waitFor();
 await field.fill('Explain rainbows.');await field.press('Enter');await page.getByText('Second question answer.',{exact:true}).waitFor();assert.equal(asks,2);assert.equal(cancels,1,'old cancellation must not be sent again for the new question');assert.deepEqual(errors,[]);console.log('PASS cancellation '+status+' handshake, composer locking and subsequent question');await page.close();}}finally{await browser.close();await server.close();}
