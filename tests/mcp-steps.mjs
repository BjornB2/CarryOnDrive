import {chromium} from 'playwright-core';
import {createServer} from 'vite';
import assert from 'node:assert/strict';
const server=await createServer({root:'web',server:{host:'127.0.0.1',port:0,watch:null,hmr:false},logLevel:'error'});await server.listen();
const browser=await chromium.launch({channel:'chrome'});
try{
 const p=await browser.newPage({locale:'nl-NL'});const url=server.resolvedUrls.local[0];
 const errors=[];p.on('pageerror',e=>errors.push(String(e)));
 const book={ID:'fixture-book',Title:'Library fixture',Name:'fixture',Language:'eng',Size:100,Ready:true};
 const app={ID:'fixture-server',Name:'Modeler',URL:'http://127.0.0.1:12345',Enabled:true};
 let stage=0,execs=0,prepares=0,confirms=0,requests=[];
 p.on('dialog',async d=>{confirms++;await d.dismiss()});
 await p.route('**/*',r=>{
 if(!r.request().url().startsWith(url))return r.abort();
 if(!r.request().url().includes('/api/'))return r.continue();
 const endpoint=r.request().url().split('/api/')[1];const raw=r.request().postData();const q=raw?JSON.parse(raw):{};
 let response={};
 if(endpoint==='mcp-plan'){
 requests.push(q);
 if(q.Continue){assert.equal(q.Continue,'opaque-token');assert.equal(q.Result,stage===0?JSON.stringify({ok:false,error:'unsupported parameter'}):'completed '+stage);stage++;}
 else stage=0;
 response=stage===2?{Done:true,Message:'Design checked'}:{Server:app,Name:'batch',Arguments:{steps:[stage]},Continue:'opaque-token'};
 }else if(endpoint==='mcp'){
 if(q.Action==='prepare'){prepares++;response={Review:{ID:'review'},Server:app};}
 if(q.Action==='resolve'){assert.equal(q.Approved,true);execs++;response={Result:stage===0?JSON.stringify({ok:false,error:'unsupported parameter'}):'completed '+stage};}
 }else response={
 preferences:{Language:'nl',Preferred:['nld','eng'],Countries:[],Regions:{NL:'EU'},FirstRun:false,Connection:'offline'},
 status:{Mode:'write',Free:50e9,Total:90e9,Path:'/test',ID:'fixture'},
 session:'test',connection:{State:'offline',Unavailable:[]},library:{Coverage:{}},
 composition:{Level:'standard',Profiles:[],Manual:{}},
 'wiki/state':{Books:[],Installed:[book],Queue:[],Job:{Status:'idle'},Writable:true,Reader:true},
 ai:{Supported:true,Active:'ai-qwen-35-4b-mlx',Files:[],Packages:[],Automatic:true,Writable:false,Memory:24*2**30,Available:12*2**30,System:'darwin / arm64'},chats:[],
 }[endpoint]||{};
 return r.fulfill({json:response});
 });
 await p.goto(url+'#test');
 const f=p.locator('.local-ai textarea');
 await p.getByLabel('Zoekbereik',{exact:true}).selectOption(book.ID);
 assert.equal(await p.getByLabel('Zoekbereik',{exact:true}).inputValue(),book.ID);
 for(const question of ['Maak een ontwerp in Modeler','Voeg daar een versteviging aan toe']){
 await f.fill(question);await f.press('Enter');
 await p.getByRole('button',{name:'Ja, gebruik Modeler',exact:true}).waitFor();
 assert.equal(execs,question.startsWith('Maak')?0:2);
 assert.equal(prepares,execs);
 if(process.env.COD_MCP_SCREENSHOT&&execs===0)await p.screenshot({path:process.env.COD_MCP_SCREENSHOT});
 await p.getByRole('button',{name:'Ja, gebruik Modeler',exact:true}).click();
 await p.getByText('Design checked',{exact:false}).last().waitFor();
 await p.waitForFunction(()=>!Array.from(document.querySelectorAll('.local-ai button')).some(b=>b.textContent==='Stop'));
 }
 assert.equal(execs,4);assert.equal(confirms,0);
 await f.fill('Probeer een andere vorm');await f.press('Enter');
 await p.getByRole('button',{name:'Annuleren',exact:true}).click();
 await p.getByText('Geannuleerd.',{exact:false}).last().waitFor();
 assert.equal(execs,4);assert.equal(prepares,4);
 await f.fill('Nog een poging');await f.press('Enter');
 await p.getByRole('button',{name:'Ja, gebruik Modeler',exact:true}).waitFor();
 await p.getByRole('button',{name:'Stop',exact:true}).click();
 await p.waitForFunction(()=>!document.querySelector('.mcp-consent'));
 assert.equal(execs,4);
 assert(requests[3].Previous.includes('Maak een ontwerp in Modeler'));
 assert.deepEqual(errors,[]);console.log('MCP incremental frontend PASS');
}finally{await browser.close();await server.close()}
