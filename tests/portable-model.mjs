import assert from 'node:assert/strict';
import { launchBrowser, screenshotPath } from "./browser.mjs";
import {createServer} from 'vite';
import {localModelChoice,modelPreferenceForSave} from '../web/portable-model.ts';
const base=process.cwd();
const file=(Name,Size,Ready=true)=>({Name,ID:'document:'+Name,Title:Name==='ai-qwen-35-2b'?'Qwen 3.5 2B GGUF':Name==='ai-qwen-35-4b'?'Qwen 3.5 4B GGUF':'llama.cpp Linux x64',Size,Ready,Queued:false});
const files=[file('ai-llama-ubuntu-x64',20e6),file('ai-qwen-35-2b',1.3e9),file('ai-qwen-35-4b',3e9)];
const fixture={Automatic:false,Model:'ai-qwen-35-9b-mlx',Active:'ai-qwen-35-2b',System:'linux / amd64',Supported:true,Memory:8e9,Available:6e9,CPUThreads:4,Writable:true,Vulkan:false,Ollama:false,Vision:false,Personal:false,DisableSystemFacts:false,DisableReaderTools:false,SupplyTools:false,Calculator:'',SystemPrompt:'',DefaultSystemPrompt:'Keep answers concise.',Files:files,Packages:files};
assert.equal(localModelChoice(fixture),'ai-qwen-35-2b');
assert.deepEqual(modelPreferenceForSave(fixture,'ai-qwen-35-2b',false),{Automatic:false,Model:'ai-qwen-35-9b-mlx'});
assert.deepEqual(modelPreferenceForSave(fixture,'ai-qwen-35-4b',true),{Automatic:false,Model:'ai-qwen-35-4b'});
assert.deepEqual(modelPreferenceForSave(fixture,'auto',true),{Automatic:true,Model:''});
assert.deepEqual(modelPreferenceForSave(fixture,'',true),{Automatic:false,Model:''});
assert.equal(localModelChoice({...fixture,Automatic:true}),'auto');
assert.equal(localModelChoice({...fixture,Model:'',Active:''}),'');
assert.equal(localModelChoice({...fixture,Active:''}),'auto');
assert.equal(localModelChoice({...fixture,Model:'ai-qwen-35-4b',Files:files.map(f=>f.Name==='ai-qwen-35-4b'?{...f,Ready:false}:f)}),'ai-qwen-35-4b');
assert.equal(fixture.Model,'ai-qwen-35-9b-mlx','helper mutated travelling preference');
const hostFixture={...fixture,System:'windows / amd64',Memory:64e9,Available:48e9,Automatic:true,Model:'',Active:'ai-qwen-35-4b',ModelPreferenceScope:'host',HostModelOverride:false};
assert.equal(localModelChoice(hostFixture),'auto','new host must display automatic rather than pin its active model');
assert.deepEqual(modelPreferenceForSave(hostFixture,'ai-qwen-35-4b',false),{Automatic:true,Model:''});
assert.equal(localModelChoice({...hostFixture,Automatic:false,Model:'ai-qwen-35-9b-mlx',HostModelOverride:true,Active:''}),'ai-qwen-35-9b-mlx','explicit host override was hidden by automatic');
const harness=`/** @jsxImportSource preact */
import {render} from 'preact';import {useState} from 'preact/hooks';import {AISettings,Assistant} from '/ai.tsx';import {DocumentIndex} from '/document-search.ts';import {setUILocale} from '/i18n.ts';import '/style.css';
const q=new URLSearchParams(location.search),locale=q.get('locale')||'nl';setUILocale(locale);const t=(n,e)=>locale==='nl'?n:e;
function Demo(){const [input,setInput]=useState('');return q.get('view')==='settings'?<AISettings session='portable' locale={locale} offline={false}/>:<Assistant session='portable' packages={[]} books={[]} index={new DocumentIndex()} reader={false} open={()=>{}} t={t} input={input} setInput={setInput} classic={()=>{}} scope='' filter={()=>{}}>{()=>null}</Assistant>};render(<Demo/>,document.getElementById('root'));`;
const server=await createServer({configFile:false,root:base+'/web',plugins:[{name:'portable-model-test',resolveId(id){if(id==='/portable-harness.tsx')return id},load(id){if(id==='/portable-harness.tsx')return harness}}],server:{host:'127.0.0.1',port:0,watch:null,hmr:false},logLevel:'error'});await server.listen();const origin=server.resolvedUrls.local[0];const browser=await launchBrowser();const errors=[],outside=[];
async function open(view,config=fixture,locale='nl'){
 const p=await browser.newPage();p.setDefaultTimeout(5000);const writes=[],batches=[];let current=structuredClone(config);p.on('pageerror',e=>errors.push(e.message));
 await p.route('**/*',r=>{const u=new URL(r.request().url());if(!u.href.startsWith(origin)){outside.push(u.href);return r.abort()}if(u.pathname==='/portable-test')return r.fulfill({contentType:'text/html',body:'<main><div id="root"></div></main><script type="module" src="/portable-harness.tsx"></script>'});if(u.pathname==='/api/ai')return r.fulfill({json:current});if(u.pathname==='/api/ai-settings'){const body=r.request().postDataJSON();writes.push(body);const keep=body.Automatic===current.Automatic&&body.Model===current.Model;const {ModelEdited,...options}=body;const scoped=current.ModelPreferenceScope==='host';const inheritedMac=scoped&&current.System.startsWith('darwin')&&!current.HostModelOverride&&ModelEdited===false&&keep&&!body.Automatic&&!!body.Model;const HostModelOverride=scoped?!inheritedMac:current.HostModelOverride;const incompatible=scoped&&HostModelOverride&&!body.Automatic&&!!body.Model&&!current.Files.some(f=>f.Name===body.Model);current={...current,...options,HostModelOverride,Active:incompatible?'':keep?current.Active:body.Automatic?'ai-qwen-35-2b':body.Model};return r.fulfill({json:current})}if(u.pathname==='/api/wiki/batch'){batches.push(r.request().postDataJSON());return r.fulfill({json:true})}if(u.pathname.startsWith('/api/'))return r.fulfill({json:[]});return r.continue()});
 await p.goto(origin+`portable-test?view=${view}&locale=${locale}`);const region=p.locator(view==='settings'?'.ai-settings':'.model-control');await region.waitFor();if(view!=='settings')await region.locator('summary').click();const select=view==='settings'?region.getByRole('combobox').first():region.getByRole('combobox',{name:locale==='nl'?'AI-model kiezen':'Choose AI model'});await select.waitFor();return {p,region,select,writes,batches};
}
async function saveSettings(page,region,locale='nl',off=false){
 const response=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/ai-settings');
 const name=off?(locale==='nl'?'AI uitschakelen':'Disable AI'):(locale==='nl'?'AI-instellingen opslaan':'Save AI settings');
 await region.getByRole('button',{name,exact:true}).click();await response;
 await page.waitForFunction(()=>{const s=document.querySelector('.ai-settings');return s&&(s.textContent.includes('Opgeslagen.')||s.textContent.includes('Saved.'))&&!s.querySelector('button.switch')?.disabled});
}
try{
 for(const locale of ['nl','en']){
  const {p,region,select,writes,batches}=await open('settings',fixture,locale);
  assert.equal(await select.inputValue(),'ai-qwen-35-2b');assert.equal(await select.locator('option:checked').isDisabled(),false);assert.equal(await select.locator('option[value="ai-qwen-35-9b-mlx"]').count(),0);
  assert.match(await region.innerText(),locale==='nl'?/tijdelijk.*2B/s:/temporarily.*2B/s);assert.deepEqual(writes,[],'opening settings overwrote preference');
  await region.getByRole('switch',{name:locale==='nl'?'Lokale systeemgegevens opvragen':'Read local system information'}).uncheck();await saveSettings(p,region,locale);
  assert.equal(writes.length,1);assert.equal(writes[0].ModelEdited,false);assert.equal(writes[0].Automatic,false);assert.equal(writes[0].Model,'ai-qwen-35-9b-mlx');assert.equal(writes[0].DisableSystemFacts,true);assert.equal(await select.inputValue(),'ai-qwen-35-2b');assert.deepEqual(batches,[]);
  // An explicit choice is submitted for this host; later permission saves retain it.
  await select.selectOption('ai-qwen-35-4b');await saveSettings(p,region,locale);assert.equal(writes[1].Model,'ai-qwen-35-4b');assert.equal(writes[1].Automatic,false);
  await region.getByRole('switch',{name:locale==='nl'?'Bibliotheekopdrachten in de chat':'Library commands in chat'}).uncheck();await saveSettings(p,region,locale);assert.equal(writes[2].Model,'ai-qwen-35-4b');assert.equal(writes[2].DisableReaderTools,true);
  for(const width of [1280,390]){await p.setViewportSize({width,height:950});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));await p.screenshot({path:screenshotPath(`cod-portable-settings-${locale}-${width}.png`)})}await p.close();
 }
 for(const locale of ['nl','en']){
  const darwinFiles=files.map(f=>f.Name==='ai-llama-ubuntu-x64'?{...f,Name:'ai-llama-mac-x64',ID:'document:ai-llama-mac-x64',Title:'llama.cpp Mac Intel'}:f);
  const darwin={...fixture,System:'darwin / amd64',ModelPreferenceScope:'host',HostModelOverride:false,Files:darwinFiles,Packages:darwinFiles};
  const {p,region,select,writes}=await open('settings',darwin,locale);
  assert.equal(await select.inputValue(),'ai-qwen-35-2b');
  await region.getByRole('switch',{name:locale==='nl'?'Lokale systeemgegevens opvragen':'Read local system information'}).uncheck();await saveSettings(p,region,locale);
  assert.equal(writes[0].ModelEdited,false);assert.equal(writes[0].Model,'ai-qwen-35-9b-mlx');assert.equal(await select.inputValue(),'ai-qwen-35-2b','unchanged legacy Mac save became unavailable');
  await select.selectOption('ai-qwen-35-4b');await saveSettings(p,region,locale);
  assert.equal(writes[1].ModelEdited,true);assert.equal(await select.inputValue(),'ai-qwen-35-4b');
  await p.close();
 }
 for(const locale of ['nl','en']){
  const {p,region,select,writes}=await open('settings',hostFixture,locale);
  assert.equal(await select.inputValue(),'auto');assert.deepEqual(writes,[]);
  assert.match(await region.innerText(),locale==='nl'?/alleen voor deze computer/:/only to this computer/);
  assert.match(await region.innerText(),locale==='nl'?/GPU-geheugen is onbekend/:/GPU memory is unknown/);
  const vulkan=region.getByRole('checkbox',{name:/Vulkan/});assert.equal(await vulkan.isChecked(),false,'RAM must not enable Vulkan');
  await region.getByRole('switch',{name:locale==='nl'?'Lokale systeemgegevens opvragen':'Read local system information'}).uncheck();await saveSettings(p,region,locale);
  assert.equal(writes[0].Automatic,true);assert.equal(writes[0].Model,'');assert.equal(writes[0].Vulkan,false,'unrelated save enabled backend');
  await select.selectOption('ai-qwen-35-2b');await vulkan.check();await saveSettings(p,region,locale);
  assert.equal(writes[1].Model,'ai-qwen-35-2b');assert.equal(writes[1].Automatic,false);assert.equal(writes[1].Vulkan,true);
  await p.close();
 }
 for(const view of ['settings','assistant']){
  const item=await open(view,hostFixture);assert.equal(await item.select.inputValue(),'auto');
  assert.match(await item.region.innerText(),/deze computer/);assert.deepEqual(item.writes,[]);await item.p.close();
  for(const Model of ['ai-qwen-35-4b','ai-qwen-35-9b-mlx','']){
   const cfg={...hostFixture,HostModelOverride:true,Automatic:false,Model,Active:'',Files:files.map(f=>({...f,Ready:false}))};cfg.Packages=cfg.Files;
   const manual=await open(view,cfg);assert.equal(await manual.select.inputValue(),Model,'explicit host choice or Off silently replaced');assert.deepEqual(manual.writes,[]);await manual.p.close();
  }
 }
 for(const target of ['auto','']){
  const {p,region,select,writes}=await open('settings');await select.selectOption(target);await saveSettings(p,region,'nl',target==='');assert.equal(writes.length,1);assert.equal(writes[0].Automatic,target==='auto');assert.equal(writes[0].Model,'');await p.close();
 }
 for(const locale of ['nl','en']){
  const {p,region,select,writes}=await open('assistant',fixture,locale);
  assert.equal(await select.inputValue(),'ai-qwen-35-2b');assert.equal(await select.locator('option:checked').isDisabled(),false);assert.equal(await select.locator('option[value="ai-qwen-35-9b-mlx"]').count(),0);assert.match(await region.locator('summary').innerText(),/2B GGUF/);assert.deepEqual(writes,[]);
  const apply=region.getByRole('button',{name:locale==='nl'?'Toepassen':'Apply',exact:true});assert(await apply.isDisabled(),'effective display must not count as a pending preference edit');
  await select.selectOption('ai-qwen-35-4b');const response=p.waitForResponse(r=>new URL(r.url()).pathname==='/api/ai-settings');await apply.click();await response;await p.waitForFunction(()=>document.querySelector('.model-control select')?.value==='ai-qwen-35-4b'&&document.querySelector('.model-control button')?.disabled);assert.equal(writes.length,1);assert.equal(writes[0].Automatic,false);assert.equal(writes[0].Model,'ai-qwen-35-4b');
  for(const width of [1280,390]){await p.setViewportSize({width,height:950});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));await p.screenshot({path:screenshotPath(`cod-portable-assistant-${locale}-${width}.png`)})}await p.close();
 }
 const missing={...fixture,Model:'ai-qwen-35-4b',Active:'',Files:files.map(f=>f.Name==='ai-qwen-35-4b'?{...f,Ready:false}:f)};missing.Packages=missing.Files;
 for(const view of ['settings','assistant']){
  const {p,select,writes}=await open(view,missing);assert.equal(await select.inputValue(),'ai-qwen-35-4b','compatible but missing manual choice must not become an automatic fallback');if(view==='assistant')assert(await select.locator('option:checked').isDisabled());assert.deepEqual(writes,[]);await p.close();
  const off={...fixture,Model:'',Active:'',Automatic:false};const item=await open(view,off);assert.equal(await item.select.inputValue(),'','Off was replaced by a model');assert.deepEqual(item.writes,[]);await item.p.close();
  const noActive=await open(view,{...fixture,Active:''});assert.equal(await noActive.select.inputValue(),'auto','incompatible saved preference without an effective model should display automatic');assert.equal(await noActive.select.locator('option:checked').isDisabled(),false);assert.deepEqual(noActive.writes,[]);await noActive.p.close();
 }
 assert.deepEqual(errors,[]);assert.deepEqual(outside,[]);
 console.log('PASS portable model: legacy display preserved; new Windows host shows automatic; permission saves do not pin active model or enable Vulkan; explicit host model/backend submit correctly; manual missing/incompatible/Off preserved; no mount writes, no external requests, NL/EN,390/1280px');
}finally{await browser.close();await server.close()}
