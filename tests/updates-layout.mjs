import assert from "node:assert/strict";
import {createServer} from "vite";
import {launchBrowser,screenshotPath} from "./browser.mjs";

const harness=`import {h,render} from 'preact';import {Updates} from '/updates.tsx';import {setUILocale} from '/i18n.ts';import '/style.css';import '/wiki.css';
window.calls=[];window.fetches=[];const nativeFetch=window.fetch;window.fetch=(...args)=>{window.fetches.push(String(args[0]));return nativeFetch(...args)};
window.paint=(state,locale='en',offline=false)=>{setUILocale(locale);render(h(Updates,{offline,tasks:h('p',{'data-testid':'queue-task'},'Existing queue task'),failed:false,state,locale,run:async(action,id,extra)=>{window.calls.push({action,id,extra})},busy:'',free:5e9}),document.getElementById('panel'));window.ready=true};`;
const server=await createServer({configFile:false,root:"web",plugins:[{name:"updates-layout-fixture",resolveId:id=>id==="/updates-layout-harness.tsx"?id:undefined,load:id=>id==="/updates-layout-harness.tsx"?harness:undefined}],server:{host:"127.0.0.1",port:0,watch:null,hmr:false},logLevel:"error"});
await server.listen();
const origin=server.resolvedUrls.local[0],browser=await launchBrowser(),errors=[],outside=[];
try {
  const page=await browser.newPage({viewport:{width:1440,height:1100}});
  page.setDefaultTimeout(5000);page.on("pageerror",error=>errors.push(error.message));
  await page.route("**/*",route=>{
    const url=new URL(route.request().url());
    if(url.origin!==new URL(origin).origin){outside.push(url.href);return route.abort()}
    if(url.pathname==="/updates-layout-fixture")return route.fulfill({contentType:"text/html",body:'<div id="app"><main><div class="wiki"><div id="panel"></div></div></main></div><script type="module" src="/updates-layout-harness.tsx"></script>'});
    return route.continue();
  });
  await page.goto(origin+"updates-layout-fixture");
  await page.waitForFunction(()=>typeof window.paint==='function');
  const longRepo="a-very-long-organization-name/technical-runtime-with-an-unusually-long-repository-name-and-no-spaces";
  const info="ZIM updates download the entire edition. Kiwix is checked online. Available downloads are shown below; other upstream releases are notices only.";
  const old={ID:"document:old",Title:"Emergency guide",Date:"2026-01-01",Size:1e6,Language:"eng",Flavour:"",File:"emergency-old.pdf"};
  const newer={...old,ID:"document:new",Date:"2026-12-30",Size:1.5e6,File:"emergency-new.pdf"};
  const fixture={Writable:true,DefinitionsRevision:"2026-12-30 / pinned-definitions-fixture",Queue:[],Updates:[{Old:old,New:newer,Remaining:1.5e6,Shortage:0,Work:2e6}],Log:{Success:"2026-12-30T12:00:00Z",Releases:[
    {Repo:"openzim/kiwix-tools",Version:"3.8.0",Latest:"3.9.0",Failed:false},
    {Repo:"ggerganov/llama.cpp",Version:"b13646",Latest:"b13699",Failed:true},
    {Repo:longRepo,Version:"v1.0.0",Latest:"v1.1.0-"+"b".repeat(64),Failed:false},
    {Repo:"meshcore-dev/MeshCore",Version:"1.10.0",Latest:"1.11.0",Failed:true},
  ],History:[{Title:"Previously downloaded guide",Version:"2026-01-01",At:"2026-12-29T12:00:00Z"}]}};
  await page.evaluate(fixture=>window.paint(fixture),fixture);
  await page.locator(".edition-release-note").first().waitFor();
  assert.equal(await page.locator(".edition-release-note").count(),4);
  assert.deepEqual(await page.locator(".edition-release-repo").allTextContents(),fixture.Log.Releases.map(row=>row.Repo));
  assert.match(await page.locator(".edition-release-versions").first().textContent(),/3\.8\.0.*→.*3\.9\.0/);
  assert.equal(await page.locator('.edition-release-state[data-state="failed"]').count(),2);
  const styles=await page.locator(".edition-release-note").evaluateAll(rows=>rows.map(row=>{
    const title=row.querySelector('.edition-release-repo'),badge=row.querySelector('.edition-release-state');
    return {font:parseFloat(getComputedStyle(title).fontSize),weight:Number(getComputedStyle(title).fontWeight),titleColor:getComputedStyle(title).color,badgeColor:getComputedStyle(badge).color,height:row.getBoundingClientRect().height,failed:row.getAttribute('role')==='alert',width:row.scrollWidth,client:row.clientWidth};
  }));
  assert(styles.every(row=>row.font===16 && row.weight<=550 && row.height<150 && row.width<=row.client+1),"release source typography/spacing overflowed");
  assert(styles.filter(row=>row.failed).every(row=>row.titleColor!==row.badgeColor),"failure color leaked across the entire source row");
  assert(styles.every(row=>row.titleColor===styles[0].titleColor),"technical source title inherited alert styling");
  const details=page.locator(".edition-update-info");
  assert.equal(await details.getAttribute("open"),null);
  assert.equal(await page.getByText(info,{exact:true}).isVisible(),false,"technical explanation still dominates the page");
  await details.getByText("Details",{exact:true}).click();
  await page.getByText(info,{exact:true}).waitFor();
  assert.match(await details.textContent(),/pinned-definitions-fixture/);
  await details.getByText("Details",{exact:true}).click();
  await page.getByRole("button",{name:"Check now",exact:true}).click();
  assert.equal(await page.evaluate(()=>window.calls.at(-1).action),"refresh");
  await page.getByRole("checkbox",{name:"Emergency guide"}).check();
  await page.getByRole("button",{name:/^Update selection/}).click();
  assert.deepEqual(await page.evaluate(()=>window.calls.at(-1).extra.ids),["document:new"]);
  await page.getByRole("button",{name:"Update",exact:true}).click();
  assert.deepEqual(await page.evaluate(()=>({action:window.calls.at(-1).action,id:window.calls.at(-1).id})),{action:"download",id:"document:new"});
  await page.getByRole("button",{name:/^Queue/}).click();
  await page.getByTestId("queue-task").waitFor();
  await page.getByRole("button",{name:"History",exact:true}).click();
  const historyTitle=page.getByText("Previously downloaded guide",{exact:true});
  await historyTitle.waitFor();
  assert(await historyTitle.evaluate(node=>parseFloat(getComputedStyle(node).fontSize)<=18),"global strong typography leaked into update history");
  await page.getByRole("button",{name:/^Available/}).click();
  await page.getByRole("checkbox",{name:"Emergency guide"}).uncheck();
  const desktop=screenshotPath("updates-desktop.png");
  await page.screenshot({path:desktop,fullPage:true});
  await page.setViewportSize({width:390,height:1100});
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth),"updates overflow on a 390px viewport");
  assert(await page.locator(".edition-release-note").evaluateAll(rows=>rows.every(row=>row.getBoundingClientRect().height<260 && getComputedStyle(row).gridTemplateColumns.split(' ').length===1)),"small viewport retained cramped side-by-side source/status columns");
  const mobile=screenshotPath("updates-390.png");await page.screenshot({path:mobile,fullPage:true});
  await page.evaluate(fixture=>window.paint(fixture,'nl',true),fixture);
  assert.equal(await page.getByRole("button",{name:"Nu controleren",exact:true}).isDisabled(),true,"offline update gate changed");
  assert.equal(await page.getByText("Releasecontrole niet gelukt",{exact:true}).count(),2);
  assert.deepEqual(errors,[]);assert.deepEqual(outside,[]);assert.deepEqual(await page.evaluate(()=>window.fetches),[]);
  console.log("PASS updates layout: compact 16px wrapping repository titles, separate version/status, localized failure color, collapsible retained explanation, 1440/390px layout, unchanged refresh/select/download/tabs/offline gates; isolated browser fixture. Screenshots: "+desktop+" ; "+mobile);
} finally {await browser.close();await server.close()}
