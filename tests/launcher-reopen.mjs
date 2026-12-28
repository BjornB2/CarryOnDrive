// Opt-in actual-binary test. Uses only a temporary empty installation/profile.
// Example: COD_LAUNCHER_REOPEN_BINARY=/path/to/Start\ macOS node tests/launcher-reopen.mjs
import assert from 'node:assert/strict';
import {mkdtempSync,mkdirSync,copyFileSync,chmodSync,writeFileSync,readFileSync,existsSync,rmSync,openSync,closeSync} from 'node:fs';
import {tmpdir} from 'node:os';import {join,resolve} from 'node:path';import {spawn} from 'node:child_process';
import {chromium} from 'playwright-core';
const binary=process.env.COD_LAUNCHER_REOPEN_BINARY;
if(!binary||process.platform==='win32'){console.log('SKIP actual launcher reopen: explicit native binary required (Mac/Linux fixture)');process.exit(0)}
const temp=mkdtempSync(join(tmpdir(),'carryon-launcher-reopen-'));chmodSync(temp,0o700);
const bin=join(temp,'bin'),install=join(temp,'Empty installation'),profile=join(temp,'Browser profile');mkdirSync(bin);mkdirSync(install);
const app=join(install,process.platform==='darwin'?'Start macOS':process.arch==='arm64'?'Start Linux ARM64':'Start Linux x64');copyFileSync(resolve(binary),app);chmodSync(app,0o700);
const handoff=join(temp,'browser-url'),log=join(temp,'launcher-stderr');
for(const name of['open','xdg-open']){const p=join(bin,name);writeFileSync(p,'#!/bin/sh\numask 077\nprintf "%s\\n" "$1" > "$COD_REOPEN_HANDOFF"\n');chmodSync(p,0o700)}
const browserOptions={channel:'chrome',headless:true,locale:'en-GB',viewport:{width:1280,height:900}};
let child,context,other;let processError=false;
const wait=ms=>new Promise(r=>setTimeout(r,ms));
async function launch(){if(existsSync(handoff))rmSync(handoff);const stderr=openSync(log,'a',0o600);child=spawn(app,[],{cwd:install,env:{...process.env,PATH:bin+':'+process.env.PATH,COD_REOPEN_HANDOFF:handoff},stdio:['ignore','ignore',stderr]});closeSync(stderr);child.on('error',()=>{processError=true});const deadline=Date.now()+45000;while(!existsSync(handoff)){assert(!processError&&child.exitCode===null&&Date.now()<deadline,'launcher startup failed');await wait(30)}const url=readFileSync(handoff,'utf8').trim();assert(url.startsWith('http://127.0.0.1:')&&url.includes('/#'),'missing private initial handoff');const origin=new URL(url).origin;while(true){const r=await fetch(origin+'/api/startup').catch(()=>null);if(r?.ok&&(await r.json()).Ready)break;assert(Date.now()<deadline,'launcher ready timeout');await wait(30)}return{url,origin}}
async function authorized(page,origin,expected){await page.goto(origin+'/',{waitUntil:'networkidle'});await page.waitForFunction(()=>!!sessionStorage.getItem('session'));const token=await page.evaluate(()=>sessionStorage.getItem('session'));assert(token===expected,'reopened session mismatch');const status=await page.evaluate(async token=>(await fetch('/api/status',{method:'POST',headers:{'X-Session':token}})).status,token);assert(status===200,'reopened page unauthorized');return token}
async function api(page,path,token){return page.evaluate(async({path,token})=>(await fetch('/api/'+path,{method:'POST',headers:{'X-Session':token}})).status,{path,token})}
async function stopped(){const deadline=Date.now()+15000;while(child.exitCode===null){assert(Date.now()<deadline,'shutdown timeout');await wait(30)}}
try{
 let first=await launch();context=await chromium.launchPersistentContext(profile,browserOptions);let p=await context.newPage();await p.goto(first.url,{waitUntil:'networkidle'});await p.waitForFunction(()=>!!sessionStorage.getItem('session'));const token=await p.evaluate(()=>sessionStorage.getItem('session'));assert(typeof token==='string'&&token.length>0,'initial login failed');await p.close();p=await context.newPage();await authorized(p,first.origin,token);
 await context.close();context=null;context=await chromium.launchPersistentContext(profile,browserOptions);p=await context.newPage();await authorized(p,first.origin,token);
 other=await chromium.launch(browserOptions);const clean=await other.newContext();const q=await clean.newPage();await q.goto(first.origin+'/',{waitUntil:'networkidle'});assert((await q.locator('main').innerText()).includes('startbestand'),'clean browser unexpectedly authorized');assert(await api(q,'status','')===403,'empty token authorized');await other.close();other=null;
 const stderr=readFileSync(log,'utf8');assert(stderr.includes(first.origin+'/'),'console missing reusable address');assert(!stderr.includes(new URL(first.url).hash.slice(1))&&!stderr.includes(token),'console exposed session credential');
 assert(await api(p,'stop',token)===204,'stop failed');await stopped();assert(await p.evaluate(()=>localStorage.getItem('carryon.browser-session'))!==null,'test must retain old cache for restart rejection');await context.close();context=null;
 const second=await launch();context=await chromium.launchPersistentContext(profile,browserOptions);p=await context.newPage();await p.goto(second.origin+'/',{waitUntil:'networkidle'});assert(await api(p,'status',token)===403,'new process accepted old token');assert((await p.locator('main').innerText()).includes('startbestand'),'new process unexpectedly authorized');await p.close();p=await context.newPage();await p.goto(second.url,{waitUntil:'networkidle'});await p.waitForFunction(()=>!!sessionStorage.getItem('session'));const next=await p.evaluate(()=>sessionStorage.getItem('session'));assert(next!==token,'process session reused');assert(await api(p,'stop',next)===204,'final stop failed');await stopped();
 console.log('PASS actual empty launcher: clean console URL, closed-tab reopen, browser restart, clean-context denial, new-process token rejection');
}catch{throw new Error('Actual launcher reopen acceptance failed; private temporary diagnostics were removed without printing credentials')}
finally{await context?.close();await other?.close();if(child&&child.exitCode===null)child.kill('SIGTERM');rmSync(temp,{recursive:true,force:true})}
