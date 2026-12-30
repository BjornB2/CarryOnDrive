// Offline CPU-only E5-small inference. Long chunks become separate rows.
import {createHash} from 'node:crypto';
import {createReadStream} from 'node:fs';
import * as fs from 'node:fs/promises';
import {createRequire} from 'node:module';
import path from 'node:path';
import {setImmediate as yieldNow} from 'node:timers/promises';
export const E5_MODEL='multilingual-e5-small:int8';
export const E5_DIMENSIONS=384;
export const E5_MODEL_SHA='dd476dd0c2514e9b9be83aeb3853fac0763e0bdf4a71645407587d77c48a2d88';
export const E5_TOKENIZER_SHA='0b44a9d7b51c3c62626640cda0e2c2f70fdacdc25bbbd68038369d14ebdf4c39';
export const E5_IDENTITY=E5_MODEL+'@'+E5_MODEL_SHA+';tokenizer-'+E5_TOKENIZER_SHA+';tokenizers-js0.3.0;nomad893c8034;character3000-overlap300;token512-overlap32-maxwindow;doc-passage-query-query;mean-l2;384';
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
 constructor({modelRoot,runtimeRoot,signal,dependencies}={}){if(!path.isAbsolute(modelRoot||'')||!path.isAbsolute(runtimeRoot||''))throw Error('Invalid E5 runtime paths');Object.assign(this,{modelRoot,runtimeRoot,signal,dependencies})}
 check(){this.signal?.throwIfAborted()}
 async start(){
  this.check();if(this.session)return;const file=path.join(this.modelRoot,'onnx','model_qint8_avx512_vnni.onnx');
  await verify(file,E5_MODEL_SHA,this.signal);await verify(path.join(this.modelRoot,'tokenizer.json'),E5_TOKENIZER_SHA,this.signal);await verify(path.join(this.modelRoot,'tokenizer_config.json'),'a1d6bc8734a6f635dc158508bef000f8e2e5a759c7d92f984b2c86e5ff53425b',this.signal);this.check();
  // Set before loading the native environment; offline inference has no telemetry.
  process.env.ORT_DISABLE_TELEMETRY='1';
  const require=createRequire(path.join(this.runtimeRoot,'package.json'));
  const {ort,Tokenizer}=this.dependencies||{ort:require('onnxruntime-node'),Tokenizer:require('@huggingface/tokenizers').Tokenizer};this.ort=ort;
  this.tokenizer=new Tokenizer(JSON.parse(await fs.readFile(path.join(this.modelRoot,'tokenizer.json'),'utf8')),JSON.parse(await fs.readFile(path.join(this.modelRoot,'tokenizer_config.json'),'utf8')));this.check();
  this.session=await ort.InferenceSession.create(file,{executionProviders:['cpu'],intraOpNumThreads:2,interOpNumThreads:1,executionMode:'sequential',graphOptimizationLevel:'all',enableCpuMemArena:false,enableMemPattern:false});
  try{this.check();if(this.session.inputNames.some(name=>!['input_ids','attention_mask','token_type_ids'].includes(name)))throw Error('Unsupported E5 model input')}catch(error){await this.close();throw error}
 }
 async documentWindows(text){await this.start();this.check();return e5Windows(this.tokenizer,text)}
 async embedTokens(ids){
  await this.start();this.check();validIDs(ids);if(ids.length>512)throw Error('E5 input exceeds 512 tokens');const mask=Array(ids.length).fill(1),feeds={};let result;
  try{
   for(const name of this.session.inputNames){const values=name==='input_ids'?ids:name==='attention_mask'?mask:Array(ids.length).fill(0);feeds[name]=new this.ort.Tensor('int64',BigInt64Array.from(values,BigInt),[1,ids.length])}
   result=await this.session.run(feeds);this.check();return e5MeanNormalize(result.last_hidden_state||result[this.session.outputNames[0]],ids.length,mask);
  }finally{if(result)for(const value of Object.values(result))value.dispose?.();for(const value of Object.values(feeds))value.dispose?.();await yieldNow();this.check()}
 }
 async embedDocuments(texts,rows){await this.start();const vectors=[];for(let i=0;i<texts.length;i++){this.check();const windows=rows?.[i]?._e5Tokens?[rows[i]._e5Tokens]:e5Windows(this.tokenizer,texts[i]);if(windows.length!==1)throw Error('E5 document windows were not prepared');vectors.push(await this.embedTokens(windows[0]))}return vectors}
 async embedQuery(text){await this.start();const vectors=[];for(const ids of e5Windows(this.tokenizer,text,true))vectors.push(await this.embedTokens(ids));return vectors}
 async close(){const session=this.session;this.session=null;this.tokenizer=null;if(session)await session.release()}
}
