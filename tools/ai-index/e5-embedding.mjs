// Offline CPU-only E5-small inference. Long chunks become separate rows.
import {createHash} from 'node:crypto';
import {createReadStream} from 'node:fs';
import * as fs from 'node:fs/promises';
import {createRequire} from 'node:module';
import path from 'node:path';
import os from 'node:os';
import {execFileSync} from 'node:child_process';
import {setImmediate as yieldNow} from 'node:timers/promises';
export const E5_MODEL='multilingual-e5-small:int8';
export const E5_DIMENSIONS=384;
export const E5_MODEL_SHA='dd476dd0c2514e9b9be83aeb3853fac0763e0bdf4a71645407587d77c48a2d88';
export const E5_TOKENIZER_SHA='0b44a9d7b51c3c62626640cda0e2c2f70fdacdc25bbbd68038369d14ebdf4c39';
export const E5_IDENTITY=E5_MODEL+'@'+E5_MODEL_SHA+';tokenizer-'+E5_TOKENIZER_SHA+';tokenizers-js0.3.0;nomad893c8034;character3000-overlap300;token512-overlap32-maxwindow;doc-passage-query-query;mean-l2;384';
// Host-local execution policy; it never changes the model or index identity.
const GiB=1024**3;
export function e5Resources({cpus,total,available}={}){
 cpus=Number.isFinite(cpus)&&cpus>0?Math.floor(cpus):1;
 total=Number.isFinite(total)&&total>0?total:8*GiB;
 available=Number.isFinite(available)&&available>=0?Math.min(available,total):Math.min(total/4,2*GiB);
 const reserve=Math.max(1.5*GiB,total*.125),headroom=Math.max(0,available-reserve);
 const threads=Math.max(1,Math.min(cpus>2?cpus-1:cpus,headroom>=4*GiB?8:headroom>=2*GiB?4:headroom>=.5*GiB?2:1));
 return {threads,rows:headroom>=4*GiB?32:headroom>=2*GiB?16:8,headroom};
}
// Node22 on Darwin reports free pages rather than reclaimable memory.
// Purgeable pages overlap other VM lists, so never add them a second time.
export function e5DarwinAvailable(vm,total,pressure=1){
 if(typeof vm!=='string'||!Number.isFinite(total)||total<=0||![1,2,4].includes(pressure))return null;
 const page=Number(vm.match(/page size of (\d+) bytes/)?.[1]);
 if(!Number.isSafeInteger(page)||page<4096||page>65536||(page&(page-1)))return null;
 const count=name=>{const n=Number(vm.match(new RegExp('^'+name+':\\s*(\\d+)\\.?(?:\\s|$)','m'))?.[1]);return Number.isSafeInteger(n)&&n>=0?n:null};
 const free=count('Pages free'),inactive=count('Pages inactive'),speculative=count('Pages speculative');
 if([free,inactive,speculative].includes(null))return null;
 const pages=free+speculative+(pressure===1?inactive:0),available=pages*page;
 return Number.isSafeInteger(available)&&available<=total?available:null;
}
export function createE5ResourceReader({platform=process.platform,cpus=()=>os.availableParallelism?.()||os.cpus().length,total=()=>os.totalmem(),available=()=>process.availableMemory?.()??os.freemem(),now=()=>performance.now(),run=(file,args)=>execFileSync(file,args,{timeout:300,maxBuffer:65536,encoding:'utf8',stdio:['ignore','pipe','ignore'],env:{...process.env,LC_ALL:'C'}})}={}){
 let cached,expires=0;
 return ()=>{
  const values={cpus:cpus(),total:total(),available:available()};if(platform!=='darwin')return values;
  if(now()>=expires||!cached){expires=now()+2000;cached={total:values.total,available:null};try{const vm=run('/usr/bin/vm_stat',[]),level=Number(String(run('/usr/sbin/sysctl',['-n','kern.memorystatus_vm_pressure_level'])).trim());cached.available=e5DarwinAvailable(vm,values.total,level)}catch{}}
  if(cached.total===values.total&&cached.available!==null)values.available=cached.available;
  return values;
 }
}
const hardware=createE5ResourceReader();

export async function e5ThreadCalibration({candidates,open,measure,close,check=()=>{},now=()=>performance.now(),budget=4000}){
 const started=now();let best=candidates[0],bestTime=Infinity,tested=[];
 for(const threads of candidates){
  check();if(tested.length&&now()-started>=budget)break;
  const session=await open(threads);let duration=0,runs=0;
  try{await measure(session);check();for(let n=0;n<2;n++){check();const start=now();await measure(session);duration+=Math.max(.001,now()-start);runs++;if(now()-started>=budget)break}}finally{await close(session)}
  duration/=runs;tested.push(threads);if(duration<bestTime*.95){bestTime=duration;best=threads}
 }
 return {threads:best,tested,milliseconds:Math.round(now()-started)};
}
function validIDs(ids){if(!Array.isArray(ids)||!ids.length||!ids.every(id=>Number.isSafeInteger(id)&&id>=0&&id<250002))throw Error('Invalid E5 token IDs');return ids}
export function e5Windows(tokenizer,text,query=false){
 if(typeof text!=='string'||!text.trim()||text.length>32768)throw Error('Invalid E5 text');
 const prefix=query?'query: ':'passage: ',full=validIDs(tokenizer.encode(prefix+text).ids);
 if(full.length<=512)return [full];
 const pre=validIDs(tokenizer.encode(prefix).ids),body=validIDs(tokenizer.encode(text,{add_special_tokens:false}).ids),budget=512-pre.length;
 if(budget<=32||pre.length>32)throw Error('Invalid E5 prefix');
 const windows=[];for(let offset=0;offset<body.length;offset+=budget-32)windows.push([...pre.slice(0,-1),...body.slice(offset,offset+budget),pre.at(-1)]);return windows;
}
export function e5MeanNormalize(output,length,mask){
 if(!output||!Array.isArray(output.dims)||output.dims.length!==3||output.dims[0]!==1||output.dims[1]!==length||output.dims[2]!==E5_DIMENSIONS||output.data?.length!==length*E5_DIMENSIONS)throw Error('Invalid E5 output');
 const vector=Array(E5_DIMENSIONS).fill(0);let count=0;
 for(let t=0;t<length;t++){if(!mask[t])continue;count++;for(let d=0;d<E5_DIMENSIONS;d++){const value=Number(output.data[t*E5_DIMENSIONS+d]);if(!Number.isFinite(value))throw Error('Invalid E5 output');vector[d]+=value}}
 if(!count)throw Error('Invalid E5 attention mask');let norm=0;for(let d=0;d<E5_DIMENSIONS;d++){vector[d]/=count;norm+=vector[d]*vector[d]}norm=Math.sqrt(norm);if(!Number.isFinite(norm)||norm<=0)throw Error('Invalid E5 normalization');return vector.map(value=>value/norm);
}
async function verify(file,expected,signal){
 signal?.throwIfAborted();const st=await fs.lstat(file);if(!st.isFile()||st.isSymbolicLink())throw Error('Invalid E5 model file');
 const digest=createHash('sha256');for await(const data of createReadStream(file)){signal?.throwIfAborted();digest.update(data)}if(digest.digest('hex')!==expected)throw Error('E5 model digest mismatch');
}
export class E5Embedding {
 constructor({modelRoot,runtimeRoot,signal,dependencies,resources,onDiagnostic}={}){if(!path.isAbsolute(modelRoot||'')||!path.isAbsolute(runtimeRoot||''))throw Error('Invalid E5 runtime paths');Object.assign(this,{modelRoot,runtimeRoot,signal,dependencies,resources,onDiagnostic});this.policy=this.readPolicy();this.threads=this.policy.threads;this.calibrated=false;this.reconsidered=false}
 check(){this.signal?.throwIfAborted()}
 async start(){
  this.check();if(this.session)return;const file=path.join(this.modelRoot,'onnx','model_qint8_avx512_vnni.onnx');
  await verify(file,E5_MODEL_SHA,this.signal);await verify(path.join(this.modelRoot,'tokenizer.json'),E5_TOKENIZER_SHA,this.signal);await verify(path.join(this.modelRoot,'tokenizer_config.json'),'a1d6bc8734a6f635dc158508bef000f8e2e5a759c7d92f984b2c86e5ff53425b',this.signal);this.check();
  // Set before loading the native environment; offline inference has no telemetry.
  process.env.ORT_DISABLE_TELEMETRY='1';
  const require=createRequire(path.join(this.runtimeRoot,'package.json'));
  const {ort,Tokenizer}=this.dependencies||{ort:require('onnxruntime-node'),Tokenizer:require('@huggingface/tokenizers').Tokenizer};this.ort=ort;
  this.tokenizer=new Tokenizer(JSON.parse(await fs.readFile(path.join(this.modelRoot,'tokenizer.json'),'utf8')),JSON.parse(await fs.readFile(path.join(this.modelRoot,'tokenizer_config.json'),'utf8')));this.check();
  this.modelFile=file;this.session=await this.openSession(this.threads);
  try{this.check();if(this.session.inputNames.some(name=>!['input_ids','attention_mask','token_type_ids'].includes(name)))throw Error('Unsupported E5 model input')}catch(error){await this.close();throw error}
 }
 async openSession(threads){return this.ort.InferenceSession.create(this.modelFile,{executionProviders:['cpu'],intraOpNumThreads:threads,interOpNumThreads:1,executionMode:'sequential',graphOptimizationLevel:'all',enableCpuMemArena:false,enableMemPattern:false})}
 readPolicy(){this.lastResources=this.resources||hardware();return this.policy=e5Resources(this.lastResources)}
 get batchRows(){return this.readPolicy().rows}
 get diagnostics(){const mb=n=>Math.max(0,Math.min(1e9,Math.floor((Number(n)||0)/1048576)));return {Threads:this.threads,BatchRows:this.policy.rows,AvailableMB:mb(this.lastResources?.available),HeadroomMB:mb(this.policy.headroom),CalibrationMS:Math.max(0,Math.min(60000,Math.round(this.calibration?.milliseconds||0)))}}
 notify(){if(typeof this.onDiagnostic==='function')this.onDiagnostic(this.diagnostics)}
 async prepareIndex(ids){
  await this.start();this.check();const current=this.readPolicy(),sample=ids.slice(0,512);
  if(this.threads>current.threads){const previous=this.session;this.session=null;await previous.release();this.threads=current.threads;this.session=await this.openSession(this.threads);this.notify()}
  const improve=this.calibrated&&!this.reconsidered&&(current.threads>(this.calibrationBudget||this.threads)||(sample.length>=192&&sample.length>=(this.calibrationTokens||512)*2));
  if((this.calibrated&&!improve)||current.threads<=2){this.calibrated=true;this.calibrationBudget=current.threads;this.calibrationTokens=this.calibrationTokens||sample.length;this.notify();return}
  if(this.calibrated)this.reconsidered=true;
  this.calibrated=true;this.calibrationBudget=current.threads;this.calibrationTokens=sample.length;const previous=this.session;this.session=null;await previous.release();
  const candidates=[2,4,8].filter(n=>n<=current.threads);
  const outcome=await e5ThreadCalibration({candidates,open:threads=>this.openSession(threads),measure:session=>this.runTokens(sample,session),close:session=>session.release(),check:()=>this.check()});
  this.threads=outcome.threads;this.calibration=outcome;this.check();this.session=await this.openSession(this.threads);this.notify();
 }
 async documentWindows(text){await this.start();this.check();return e5Windows(this.tokenizer,text)}
 async embedTokens(ids){
  await this.start();return this.runTokens(ids,this.session);
 }
 async runTokens(ids,session){
  this.check();validIDs(ids);if(ids.length>512)throw Error('E5 input exceeds 512 tokens');const mask=Array(ids.length).fill(1),feeds={};let result;
  try{
   for(const name of session.inputNames){const values=name==='input_ids'?ids:name==='attention_mask'?mask:Array(ids.length).fill(0);feeds[name]=new this.ort.Tensor('int64',BigInt64Array.from(values,BigInt),[1,ids.length])}
   result=await session.run(feeds);this.check();return e5MeanNormalize(result.last_hidden_state||result[session.outputNames[0]],ids.length,mask);
  }finally{if(result)for(const value of Object.values(result))value.dispose?.();for(const value of Object.values(feeds))value.dispose?.();await yieldNow();this.check()}
 }
 async embedDocuments(texts,rows){await this.start();const prepared=texts.map((text,i)=>{const windows=rows?.[i]?._e5Tokens?[rows[i]._e5Tokens]:e5Windows(this.tokenizer,text);if(windows.length!==1)throw Error('E5 document windows were not prepared');return windows[0]});if(prepared.length)await this.prepareIndex(prepared.reduce((longest,ids)=>ids.length>longest.length?ids:longest,[]));const vectors=[];for(const ids of prepared){this.check();vectors.push(await this.embedTokens(ids))}return vectors}
 async embedQuery(text){await this.start();const vectors=[];for(const ids of e5Windows(this.tokenizer,text,true))vectors.push(await this.embedTokens(ids));return vectors}
 async close(){const session=this.session;this.session=null;this.tokenizer=null;if(session)await session.release()}
}
