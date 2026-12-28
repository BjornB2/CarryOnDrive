import assert from 'node:assert/strict';
import {createServer} from 'vite';
import {launchBrowser,screenshotPath} from './browser.mjs';
import {withAIRequirements} from '../web/ai-requirements.ts';
import {compose} from '../web/composition.ts';

const runtimeName='ai-indexer-darwin-arm64', modelName='ai-qwen-35-2b-mlx', nomicName='ai-nomic-embed-text-v15';
const file=(Name,Size,extra={})=>({Name,ID:'document:'+Name,Title:Name,Size,Ready:false,Queued:false,...extra});
const runtime=file(runtimeName,80e6,{Title:'AI runtime · Mac Apple Silicon',UnpackedSize:250e6,DownloadAvailable:true,SourceCodeURL:'https://example.invalid/runtime-corresponding-source.tar.gz'});
const nomic=file(nomicName,274302450,{Title:'Nomic Embed Text v1.5',DownloadAvailable:true,SourceCodeURL:'https://huggingface.co/nomic-ai/nomic-embed-text-v1.5'});
const model=file(modelName,1.9e9,{Title:'Qwen 3.5 2B · Ollama MLX',Requires:runtimeName});
const allRuntimes=['darwin-arm64','darwin-amd64','linux-amd64','linux-arm64','windows-amd64'].map(platform=>file('ai-indexer-'+platform,80e6,{DownloadAvailable:true}));
const dependencyFixture=[...allRuntimes,nomic,model,file('other-model',12,{Requires:runtimeName+','+nomicName}),file('third-model',15,{Requires:'ai-indexer-linux-amd64,'+nomicName})];
assert.deepEqual(withAIRequirements(dependencyFixture,[modelName,'other-model','third-model']).map(f=>f.Name),[runtimeName,modelName,nomicName,'other-model','ai-indexer-linux-amd64','third-model']);
assert.deepEqual(withAIRequirements(dependencyFixture,[]),[]);
assert.equal(dependencyFixture[0].Ready,false,'selection helper mutated readiness');
const cycle=[{Name:'a',Requires:'b'},{Name:'b',Requires:'a'}];assert.deepEqual(withAIRequirements(cycle,['a']).map(f=>f.Name),['b','a']);
const book=(Name,Size,extra={})=>({Name,ID:'document:'+Name,Title:Name,Size,Format:'BIN',Language:'mul',Flavour:'',Category:'software',Date:'1',File:Name,...extra});
const sharedRuntime=book(runtimeName,80,{UnpackedSize:250}),one=book('one',100,{Requires:runtimeName}),two=book('two',200,{Requires:runtimeName});
const books=[one,two,sharedRuntime],groups=books.map(b=>({key:b.Name,books:[b],profiles:b===sharedRuntime?[]:['demo'],search:''}));
const plan={Profiles:['demo'],Languages:null,Level:'compact',Manual:{}};
const cat={Books:books,Installed:[],Queue:[],Pending:[],Job:{},Writable:true,Reader:false};
const composed=compose(groups,plan,cat);assert.equal(composed.bytes,630,'shared extracted runtime space must count once');assert.equal(composed.orders.length,3);assert.equal(composed.rows.find(r=>r.book.Name===runtimeName).requiredBy.length,2);
const reserved=compose(groups,plan,{...cat,Queue:[sharedRuntime],Pending:[{...sharedRuntime,Received:30}]});assert.equal(reserved.bytes,300);assert.equal(reserved.reserved,300,'queued archive remainder plus extracted space must stay reserved');
assert(compose(groups,{...plan,Manual:{one:{Selected:false,Variant:''}}},cat).orders.some(r=>r.book.Name===runtimeName),'deselecting one model removed shared requirement');

const harness=`/** @jsxImportSource preact */
import {render} from 'preact';import {useState} from 'preact/hooks';import {AISettings} from '/ai.tsx';import {Wikipedia} from '/wiki.tsx';import {useAIIndex} from '/ai-index.tsx';import {ModelPicker,filesFor} from '/model-picker.tsx';import {loadLocale,setUILocale} from '/i18n.ts';import '/style.css';
const q=new URLSearchParams(location.search),locale=q.get('locale')||'en',offline=q.get('offline')==='1';setUILocale(locale);
function Index(){const i=useAIIndex({session:'setup',locale});return i.panel([],{Books:[]},offline)}
function Picker(){const [selected,change]=useState([]);const data=window.fixture;return <><ModelPicker data={data} selected={selected} change={change} nl={locale==='nl'} disabled={false}/><output id='selected'>{JSON.stringify(filesFor(data,selected).map(f=>f.Name))}</output></>}
function Catalog(){return <Wikipedia session='setup' locale={locale} initialManage={true} catalog={true} home={false} composer={null} driveWritable={true} mapPage={false} navigate={()=>{}} onManage={()=>{}} compose={()=>{}} unavailable={[]} offline={false} setup={false} prepared={()=>{}} geography={{prefs:{Language:locale,Preferred:['eng'],Countries:[]},regions:{}}} preferred={['eng']} free={1e12} total={1e12}/>};
await loadLocale(locale);render(q.get('view')==='catalog'?<Catalog/>:q.get('view')==='settings'?<AISettings session='setup' locale={locale} offline={offline}/>:q.get('view')==='picker'?<Picker/>:<Index/>,document.getElementById('root'));`;
const server=await createServer({configFile:false,root:process.cwd()+'/web',plugins:[{name:'ai-setup-test',resolveId(id){if(id==='/setup-harness.tsx')return id},load(id){if(id==='/setup-harness.tsx')return harness}}],server:{host:'127.0.0.1',port:0,watch:null,hmr:false},logLevel:'error'});await server.listen();const origin=server.resolvedUrls.local[0];const browser=await launchBrowser();const errors=[],outside=[];
function config(){return {System:'darwin / arm64',Memory:24e9,Available:20e9,CPUThreads:8,Supported:false,HardwareSupported:true,RuntimeReady:false,ModelReady:false,SetupRequired:true,Writable:true,Automatic:true,Model:'',Active:'',Vulkan:false,HardwareWarningDismissed:true,DefaultSystemPrompt:'Be concise.',Files:[model],Packages:[runtime,nomic,model],SetupPackages:[runtime]}}
function indexConfig(){return {Mode:'manual',Writable:true,Supported:false,HardwareSupported:true,RuntimeReady:false,ModelReady:false,SetupRequired:true,SetupPackages:[runtime,nomic],Running:false,Stage:'idle',Read:0,Total:0,Chunks:0,Sources:[{ID:'document:demo',Title:'Demo source',Format:'TXT',State:'unindexed',Selected:true,Indexed:0,Chunks:0,Total:0}]}}
async function open(view,options={}){
 const p=await browser.newPage({viewport:{width:1280,height:950},locale:'en-GB'});p.setDefaultTimeout(7000);const batches=[],starts=[],writes=[];let ai=structuredClone(options.ai||config()),index=structuredClone(options.index||indexConfig());
 p.on('pageerror',e=>errors.push(e.message));
 await p.route('**/*',r=>{const u=new URL(r.request().url());if(!u.href.startsWith(origin)){outside.push(u.href);return r.abort()}if(u.pathname==='/setup-test')return r.fulfill({contentType:'text/html',body:'<main><div id="root"></div></main><script type="module" src="/setup-harness.tsx"></script>'});if(u.pathname==='/api/ai')return r.fulfill({json:ai});if(u.pathname==='/api/wiki/state'){const Books=[...index.SetupPackages].map(f=>({...book(f.Name,f.Size),...f,Format:'JSON',Purpose:'ai',Publisher:'Fixture upstream',SoftwareSeries:f.Name,SourceURL:'https://example.invalid/runtime.zip',License:'GPL-3.0-only and retained upstream licences'}));return r.fulfill({json:{Books,Installed:[],Queue:[],Pending:[],Job:{Status:'idle'},Writable:true,Reader:true,Updated:'2026-12-28'}})}if(u.pathname==='/api/ai-index/status')return r.fulfill({json:index});if(u.pathname==='/api/wiki/batch'){const body=r.request().postDataJSON();batches.push(body);for(const target of [ai.Packages,ai.SetupPackages,index.SetupPackages])for(const f of target||[])if(body.includes(f.ID))f.Queued=true;return r.fulfill({json:true})}if(u.pathname==='/api/ai-index/start'){starts.push(r.request().postDataJSON());index={...index,Running:true,Stage:'starting'};return r.fulfill({json:index})}if(u.pathname==='/api/ai-settings'){writes.push(r.request().postDataJSON());return r.fulfill({json:ai})}if(u.pathname.startsWith('/api/'))return r.fulfill({json:[]});return r.continue()});
 await p.addInitScript(data=>{window.fixture=data},ai);
 await p.goto(origin+`setup-test?view=${view}&locale=${options.locale||'en'}&offline=${options.offline?'1':'0'}`);await p.locator(view==='settings'?'.ai-settings':view==='picker'?'.model-picker':view==='catalog'?'.wiki':'.index-panel').waitFor();return {p,batches,starts,writes,complete(){for(const f of index.SetupPackages)f.Ready=true;index={...index,SetupRequired:false,RuntimeReady:true,ModelReady:true,Supported:true}},ai,index};
}
try{
 for(const locale of ['en','nl']){
  const {p,batches,starts,complete}=await open('index',{locale});const setup=p.locator('.ai-setup');await setup.waitFor();const sources=setup.locator('.ai-source-details');assert.equal(await sources.locator('a').first().isVisible(),false,'source links dominate collapsed setup');await sources.locator('summary').click();assert.equal(await sources.getByRole('link',{name:locale==='nl'?'Broncode':'Source code',exact:true}).count(),2);assert.equal(await sources.locator('a').first().getAttribute('href'),runtime.SourceCodeURL);assert.equal(await sources.locator('a').first().getAttribute('rel'),'noopener noreferrer');await sources.locator('summary').click();assert.deepEqual(batches,[]);assert.deepEqual(starts,[]);assert.equal(await p.getByText(locale==='nl'?'Indexeren wordt op deze computer nog niet ondersteund.':'Indexing is not yet supported on this computer.',{exact:true}).count(),0,'missing software incorrectly labelled unsupported');
  const start=p.getByRole('button',{name:locale==='nl'?'Starten / hervatten':'Start / resume',exact:true});assert(await start.isDisabled());
  await setup.getByRole('button',{name:/^(Download|Downloaden) ·/}).click();assert.deepEqual(batches,[[runtime.ID,nomic.ID]]);assert(await setup.getByRole('button',{name:locale==='nl'?'In wachtrij':'Queued',exact:true}).isDisabled());assert.deepEqual(starts,[],'setup initiated indexing');
  complete();await setup.waitFor({state:'detached'});assert.equal(await start.isDisabled(),false);await start.click();assert.deepEqual(starts,[{IDs:['document:demo']}]);await p.close();
 }
 {
  const idx=indexConfig();idx.SetupPackages[0]={...idx.SetupPackages[0],Ready:true};idx.RuntimeReady=true;const {p,batches}=await open('index',{index:idx});await p.locator('.ai-setup').getByRole('button',{name:/Download ·/}).click();assert.deepEqual(batches,[[nomic.ID]],'already installed runtime scheduled again');await p.close();
 }
 for(const options of [{offline:true},{index:{...indexConfig(),Writable:false}},{index:{...indexConfig(),SetupPackages:[{...runtime,DownloadAvailable:false},nomic]}}]){
  const {p,batches}=await open('index',options);const button=p.locator('.ai-setup button');assert(await button.isDisabled());assert.deepEqual(batches,[]);if(options.index?.SetupPackages?.[0]?.DownloadAvailable===false)assert.match(await p.locator('.ai-setup').innerText(),/Available after release publication/);await p.close();
 }
 for(const locale of ['en','nl']){
  const {p,batches,writes}=await open('settings',{locale});const region=p.locator('.ai-settings');await region.getByRole('combobox').first().selectOption(modelName);const button=region.locator('button.switch');assert.equal(await button.isDisabled(),false);assert.match(await region.locator('.ai-required-files').innerText(),/AI runtime/);await button.click();assert.deepEqual(new Set(batches[0]),new Set([runtime.ID,model.ID]));assert.deepEqual(writes,[],'download pinned a model preference or enabled AI');await p.close();
 }
 {
  const ai=config();ai.Packages=ai.Packages.map(f=>f.Name===modelName?{...f,Ready:true}:f);const {p,batches}=await open('settings',{ai});await p.locator('.ai-settings').getByRole('combobox').first().selectOption(modelName);await p.locator('button.switch').click();assert.deepEqual(batches,[[runtime.ID]],'existing model bytes needlessly downloaded');await p.close();
 }
 {
  const ai=config();ai.Packages=ai.Packages.map(f=>f.Name===runtimeName?{...f,Queued:true}:f);ai.SetupPackages=ai.Packages.filter(f=>f.Name===runtimeName);const {p,batches}=await open('settings',{ai});await p.locator('.ai-settings').getByRole('combobox').first().selectOption(modelName);const button=p.locator('button.switch');assert.equal(await button.isDisabled(),false,'queued dependency blocked explicit remaining model download');assert.match(await button.innerText(),/1\.9 GB/);await button.click();assert.deepEqual(batches,[[model.ID]],'queued runtime counted or scheduled twice');await p.close();
 }
 {
  const ai=config();ai.Packages=ai.Packages.map(f=>f.Name===runtimeName?{...f,DownloadAvailable:false}:f);ai.SetupPackages=ai.Packages.filter(f=>f.Name===runtimeName);const {p,batches}=await open('settings',{ai});await p.locator('.ai-settings').getByRole('combobox').first().selectOption(modelName);assert(await p.locator('button.switch').isDisabled());assert.deepEqual(batches,[]);await p.close();
 }
 {
  const ai=config();ai.Packages.push(file('ai-qwen-35-4b-mlx',3.9e9,{Requires:runtimeName}));const {p,batches}=await open('picker',{ai});const checks=p.locator('.model-choice input[type=checkbox]');await checks.nth(0).check();await checks.nth(1).check();const selected=JSON.parse(await p.locator('#selected').innerText());assert.equal(selected.filter(name=>name===runtimeName).length,1);assert(selected.includes(modelName)&&selected.includes('ai-qwen-35-4b-mlx'));await checks.nth(0).uncheck();assert((JSON.parse(await p.locator('#selected').innerText())).includes(runtimeName),'shared runtime removed with one model');assert.deepEqual(batches,[]);await p.close();
 }
 {
  const intel=file('ai-llama-mac-x64',16916559,{Title:'llama.cpp · macOS Intel',DownloadAvailable:true}),gguf=file('ai-qwen-35-08b',532e6,{Title:'Qwen 3.5 0.8B · GGUF'}),foreign=file('ai-llama-win-cpu-x64',20e6);
  const ai={...config(),System:'darwin / amd64',Supported:true,Files:[intel,gguf],Packages:[intel,gguf,foreign],SetupPackages:[]};
  const {p,batches}=await open('settings',{ai});await p.locator('.ai-settings').getByRole('combobox').first().selectOption(gguf.Name);const region=p.locator('.ai-required-files');assert.match(await region.innerText(),/macOS Intel/);assert.doesNotMatch(await region.innerText(),/win-cpu/);await p.locator('button.switch').click();assert.deepEqual(new Set(batches[0]),new Set([intel.ID,gguf.ID]),'Intel settings did not select only the current host engine');await p.close();
  const picker=await open('picker',{ai});await picker.p.locator('.model-choice input').first().check();assert((JSON.parse(await picker.p.locator('#selected').innerText())).includes(intel.Name),'portable selection excluded downloadable Intel engine');assert.deepEqual(picker.batches,[]);await picker.p.close();
 }
 {const idx=indexConfig();idx.SetupPackages[0]={...runtime,SourceCodeURL:'javascript:alert(1)'};const {p}=await open('index',{index:idx});await p.locator('.ai-source-details summary').click();assert.equal(await p.locator('.ai-source-details a').count(),1,'unsafe source URL became a link');assert.equal(await p.locator('a[href^=\"javascript:\"]').count(),0);await p.close();}
 {const idx=indexConfig();idx.SetupPackages[0]={...runtime,DownloadAvailable:false};const {p}=await open('index',{index:idx});await p.locator('.ai-source-details summary').click();assert.equal(await p.locator('.ai-source-details a').count(),1,'unpublished runtime source URL became active');assert.equal(await p.locator(`a[href=\"${runtime.SourceCodeURL}\"]`).count(),0);await p.close();}
 {const {p,batches}=await open('catalog');await p.getByRole('button',{name:'Local AI',exact:true}).click();const row=p.locator('.wk-row').filter({hasText:runtime.Title});await row.getByRole('button',{name:'Source details',exact:true}).click();const dialog=p.locator('dialog[open]').filter({has:p.locator('#wk-source-heading')});const link=dialog.getByRole('link',{name:'Source code',exact:true});assert.equal(await link.getAttribute('href'),runtime.SourceCodeURL);assert.equal(await link.getAttribute('target'),'_blank');assert.deepEqual(batches,[],'reading source details started a download');await p.close();}
 for(const locale of ['de','ga','mt','el']){
  const {p}=await open('index',{locale});const setup=p.locator('.ai-setup');await setup.waitFor();assert.doesNotMatch(await setup.locator('h3').innerText(),/^Required AI components$/);for(const width of [1280,390]){await p.setViewportSize({width,height:950});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'setup horizontal overflow '+locale+width);await p.screenshot({path:screenshotPath(`ai-runtime-setup-${locale}-${width}.png`)})}await p.close();
 }
 assert.deepEqual(errors,[]);assert.deepEqual(outside,[]);console.log('PASS explicit empty AI setup: hardware/software distinction, native runtime+Nomic selection, queued/ready progression, no auto index/download/preference writes, existing-model/runtime deduplication, offline/read-only/unpublished gates, shared model requirements, four extra locales and desktop/narrow layouts. Browser fixtures only.');
}finally{await browser.close();await server.close()}
