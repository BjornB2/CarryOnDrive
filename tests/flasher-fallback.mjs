import {chromium} from "playwright-core";
import {createServer} from "vite";
import assert from "node:assert/strict";
const harness=`import {h,render} from 'preact';import {Packs} from '/radio.tsx';render(h(Packs,{session:'test-session',catalog:false,disabled:false,budget:1e12,size:n=>String(n),t:(nl,en)=>nl}),document.getElementById('root'));`;
const server=await createServer({root:"web",plugins:[{name:"flasher-test",resolveId(id){if(id==="/flasher-harness.tsx")return id},load(id){if(id==="/flasher-harness.tsx")return harness}}],server:{host:"127.0.0.1",port:0,watch:null,hmr:false},logLevel:"error"});
await server.listen();const browser=await chromium.launch({channel:"chrome"});
const origin=server.resolvedUrls.local[0];
try {
 for(const name of ["Safari","Firefox"]){
  const context=await browser.newContext({userAgent:name});
  await context.addInitScript(()=>{
   Object.defineProperty(navigator,'serial',{value:undefined});
   Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async text=>{window.copied=text}}});
  });
  const p=await context.newPage(); p.setDefaultTimeout(6000);p.on("pageerror",e=>console.log("pageerror",e.stack));
  let installers=true;let external=0;
  const rows=()=>[0,1].map(i=>({APKURL:origin+"android.apk",Store:"https://example.invalid",AndroidVersion:"test",APKSize:1,BrowserBytes:0,BrowserInstallers:installers?[{ID:'chrome-local',Title:'Chrome · macOS'},{ID:'brave-local',Title:'Brave · macOS'}]:[],Chromium:false,ChromiumBusy:false,Present:true,Ready:true,Busy:false,Failed:false,URL:origin+'flasher-'+i+'/',ClientURL:origin+'client-'+i+'/',Total:10,Done:10,Revision:'test',Firmware:'test',ClientVersion:'test'}));
  await p.route('**/*',async r=>{
   if(!r.request().url().startsWith(origin)){external++;return r.abort()}
   if(new URL(r.request().url()).pathname==='/flasher-test')return r.fulfill({contentType:'text/html',body:'<div id="root"></div><script type="module" src="/flasher-harness.tsx"></script>'});
   if(new URL(r.request().url()).pathname==='/api/packs')return r.fulfill({json:rows()});
   return r.continue();
  });
  await p.goto(origin+'flasher-test');
  try {await p.locator('.radio-row').first().waitFor();} catch(e){console.log((await p.locator('body').innerText()).slice(0,1000));throw e}
  assert.equal(await p.locator('.radio-alternatives').count(),2);
  for(const i of [0,1]){
   const row=p.locator('.radio-row').nth(i);
   await row.getByRole('button',{name:'Link kopiëren',exact:true}).first().click();
   assert.equal(await p.evaluate(()=>window.copied),origin+'flasher-'+i+'/');
   await row.getByText('Link gekopieerd',{exact:true}).waitFor();
   assert.match(await row.innerText(),/Laat CarryOnDrive open/);
   const forms=await row.locator('form[action="/api/software-copy"]').evaluateAll(fs=>fs.map(f=>({method:f.method,action:new URL(f.action).pathname,session:f.querySelector('[name=session]').value,id:f.querySelector('[name=id]').value})));
   assert.deepEqual(forms.map(f=>f.id),['chrome-local','brave-local']);
   assert(forms.every(f=>f.method==='post'&&f.action==='/api/software-copy'&&f.session==='test-session'));
  }
  await p.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async()=>{throw Error('denied')}}}));
  await p.locator('.radio-row').first().getByRole('button',{name:'Link kopiëren',exact:true}).first().click();
  await p.getByText('Kopieer de geselecteerde link handmatig.').waitFor();
  installers=false;
  await p.getByRole('button',{name:'Installers op schijf opnieuw controleren'}).first().click();
  await p.waitForFunction(()=>document.querySelectorAll('form[action="/api/software-copy"]').length===0);
  assert.equal(external,0);
  console.log(name+': simulated missing Web Serial, both flashers, clipboard/fallback and available-only installers PASS');
  await context.close();
 }
}finally{await browser.close();await server.close()}
