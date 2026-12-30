import assert from "node:assert/strict";
import {createServer} from "vite";
import {launchBrowser,screenshotPath} from "./browser.mjs";

const harness=`import {h,render} from 'preact';
import {IndexQueue} from '/index-queue.tsx';
import {setUILocale} from '/i18n.ts';
import '/style.css';
setUILocale('en');
window.fetches=[];const originalFetch=window.fetch;window.fetch=(...args)=>{window.fetches.push(String(args[0]));return originalFetch(...args)};
window.lastInput=null;window.beforeInput='';
window.paint=(items,running=false,sourceID,locale='en')=>{
  items.forEach(Object.freeze);Object.freeze(items);window.lastInput=items;window.beforeInput=JSON.stringify(items);
  render(h(IndexQueue,{locale,items,running,sourceID}),document.getElementById('panel'));
};
window.paint([],false);window.ready=true;`;
const server=await createServer({configFile:false,root:"web",plugins:[{
  name:"index-queue-fixture",resolveId:id=>id==="/index-queue-harness.tsx"?id:undefined,
  load:id=>id==="/index-queue-harness.tsx"?harness:undefined,
}],server:{host:"127.0.0.1",port:0,watch:null,hmr:false},logLevel:"error"});
await server.listen();
const origin=server.resolvedUrls.local[0],browser=await launchBrowser(),errors=[],outside=[];
try {
  const page=await browser.newPage({viewport:{width:1280,height:800}});
  page.setDefaultTimeout(5000);
  page.on("pageerror",error=>errors.push(error.message));
  await page.route("**/*",route=>{
    const url=new URL(route.request().url());
    if(url.origin!==new URL(origin).origin){outside.push(url.href);return route.abort()}
    if(url.pathname==="/index-queue-fixture")return route.fulfill({contentType:"text/html",body:'<div id="app"><main><div id="panel" class="index-panel"></div></main></div><script type="module" src="/index-queue-harness.tsx"></script>'});
    return route.continue();
  });
  await page.goto(origin+"index-queue-fixture");
  await page.waitForFunction(()=>window.ready);
  const queue=page.getByRole("region",{name:"Indexing queue"});
  await queue.getByText("No sources in the queue.",{exact:true}).waitFor();
  assert.equal(await queue.getByRole("listitem").count(),0);

  const initial=[
    {ID:"z",Title:"Zulu radio manual",State:"active",Model:"nomic-embed-text:v1.5"},
    {ID:"a",Title:"Alpha encyclopedia",State:"queued",Model:"nomic-embed-text:v1.5"},
    {ID:"nl",Title:"Nederlandse noodbronnen",State:"queued",Model:"multilingual-e5-small:int8"},
  ];
  const paint=async(items,running=false,sourceID,locale="en")=>{
    await page.evaluate(({items,running,sourceID,locale})=>window.paint(items,running,sourceID,locale),{items,running,sourceID,locale});
    await page.waitForFunction(()=>document.querySelectorAll('.index-queue li').length===window.lastInput.length);
  };
  const titles=()=>page.locator(".index-queue-source>span").allTextContents();
  await paint(initial,true,"z");
  assert.deepEqual(await titles(),initial.map(row=>row.Title),"render processing order, never alphabetical order");
  assert.equal(await page.locator('.index-queue li[aria-current="step"]').count(),1);
  assert.equal(await page.locator('.index-queue li[aria-current="step"] .index-queue-source>span').textContent(),"Zulu radio manual");
  assert.deepEqual(await page.locator(".index-queue-state").allTextContents(),["Running","Queued","Queued"]);
  assert.deepEqual(await page.locator(".index-queue-source>small").allTextContents(),["Nomic","Nomic","E5-small"]);
  await page.getByText("Alpha encyclopedia",{exact:true}).click();
  assert.equal(await page.locator(".index-queue :is(button,input,select)").count(),0,"queue view has no mutation controls");
  assert(await page.evaluate(()=>JSON.stringify(window.lastInput)===window.beforeInput),"render/click mutated input queue");
  assert.deepEqual(await page.evaluate(()=>window.fetches),[],"view unexpectedly called an API");

  const next=[{...initial[1],State:"active"},initial[2]];
  await paint(next,true,"a");
  assert.deepEqual(await titles(),next.map(row=>row.Title),"completion/active-source updates left stale rows");
  assert.equal(await page.getByText("Zulu radio manual",{exact:true}).count(),0);
  await paint(next,false,"a");
  assert.deepEqual(await page.locator(".index-queue-state").allTextContents(),["Paused","Queued"]);
  assert.equal(await page.locator('.index-queue li[aria-current="step"]').count(),0,"stale active ID looked running while paused");

  const blocked=[{ID:"bad",Title:"Damaged manual",State:"error",Model:"nomic-embed-text:v1.5"},
    {ID:"scan",Title:"Scanned booklet",State:"no-text",Model:"multilingual-e5-small:int8"},
    {ID:"resume",Title:"Resumable source",State:"paused",Model:"multilingual-e5-small:int8"}];
  await paint(blocked);
  assert.deepEqual(await page.locator(".index-queue-state").allTextContents(),["Failed","Text unavailable","Paused"]);
  assert.deepEqual(await titles(),blocked.map(row=>row.Title));

  const many=Array.from({length:12},(_,i)=>({ID:String(i),Title:i===0?"Current source":`Queued source ${i+1}`,State:i===0?"active":"queued",Model:"multilingual-e5-small:int8"}));
  await paint(many,true,"0");
  const dimensions=await page.locator(".index-queue>ol").evaluate(list=>({client:list.clientHeight,scroll:list.scrollHeight}));
  assert(dimensions.client<=230 && dimensions.scroll>dimensions.client,"long queue did not stay compact and scrollable");
  assert.equal(await page.locator(".index-queue>ol").getAttribute("tabindex"),"0","long queue cannot receive keyboard scroll focus");
  const screenshot=screenshotPath("index-queue-desktop.png");
  await page.screenshot({path:screenshot});
  await page.setViewportSize({width:390,height:800});
  await paint([{ID:"long",Title:"A very long source title that should wrap without pushing the queue beyond the edge of the window",State:"error",Model:"nomic-embed-text:v1.5"}]);
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth),"queue caused horizontal overflow");
  await paint([],false,undefined,"nl");
  await page.getByRole("region",{name:"Indexeerwachtrij"}).getByText("Geen bronnen in de wachtrij.",{exact:true}).waitFor();
  assert.deepEqual(errors,[]);assert.deepEqual(outside,[]);assert.deepEqual(await page.evaluate(()=>window.fetches),[]);
  console.log("PASS index queue: backend order, active/update/removal, paused/error/no-text/empty states, compact keyboard-scrollable layout, no input mutation/actions/API calls; isolated browser fixture. Screenshot: "+screenshot);
} finally {
  await browser.close();await server.close();
}
