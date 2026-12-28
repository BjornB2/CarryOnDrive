// A separately owned local CPU embedding server. Never borrows the chat server.
import {spawn} from 'node:child_process';
import * as fs from 'node:fs/promises';
import path from 'node:path';
import net from 'node:net';
import {embeddingCapabilities} from './embedding-performance.mjs';
import {embeddingStderrDiagnostics} from './embedding-diagnostics.mjs';
export function embeddingFallbackEligible(error, runner, signal) {
 return !signal.aborted && typeof runner==='string' && path.isAbsolute(runner) && [500,502,503].includes(error?.embeddingHTTPStatus);
}
export function embeddingVectors(value,count) {
 if(!Array.isArray(value)||value.length!==count||value.some(v=>!Array.isArray(v)||v.length!==768||v.some(x=>!Number.isFinite(x))))throw Error('Invalid Nomic vectors');
 return value;
}
// Nomic's pinned GGUF has a 2048-token context. Ollama reserves BOS/EOS,
// clips content tokens, detokenizes, then embeds the reconstructed string.
export async function truncateNomicInput(input,post) {
 let changed=false;const output=[];
 for(const text of input){
  const response=await post('/tokenize',{content:text,add_special:false});if(!response.ok)throw Error('Local embedding fallback tokenizer failed');
  const body=await response.json();if(!Array.isArray(body.tokens)||body.tokens.some(x=>!Number.isInteger(x)||x<0))throw Error('Invalid Nomic tokenizer response');
  if(body.tokens.length<=2046){output.push(text);continue}
  const decoded=await post('/detokenize',{tokens:body.tokens.slice(0,2046)});if(!decoded.ok)throw Error('Local embedding fallback detokenizer failed');
  const result=await decoded.json();if(typeof result.content!=='string')throw Error('Invalid Nomic detokenizer response');
  output.push(result.content);changed=true;
 }
 return changed?output:null;
}
export class LocalEmbeddingRunner {
 constructor({runner,model,signal,fetchImpl=fetch,spawnImpl=spawn,startupMs=30000,stopMs=3000,onCapabilities=()=>{}}) {
  Object.assign(this,{runner,model,signal,fetchImpl,spawnImpl,startupMs,stopMs,onCapabilities});this.capabilities=embeddingCapabilities();this.capabilitiesReported=false;this.child=null;this.closed=null;this.host='';this.diagnostics=embeddingStderrDiagnostics();this.error=false;
 }
 async start() {
  this.signal.throwIfAborted();if(this.child)return;
  if(!path.isAbsolute(this.runner)||!(await fs.stat(this.runner)).isFile())throw Error('Local embedding fallback runner unavailable');
  const port=await new Promise((resolve,reject)=>{const server=net.createServer();server.once('error',reject);server.listen(0,'127.0.0.1',()=>{const p=server.address().port;server.close(()=>resolve(p))})});
  this.signal.throwIfAborted();this.host='http://127.0.0.1:'+port;
  const env=Object.fromEntries(Object.entries(process.env).filter(([key])=>!key.startsWith('LD_')&&!key.startsWith('DYLD_')));Object.assign(env,{OMP_NUM_THREADS:'2',OPENBLAS_NUM_THREADS:'2',VECLIB_MAXIMUM_THREADS:'2'});
  this.child=this.spawnImpl(this.runner,['--host','127.0.0.1','--port',String(port),'-m',this.model,'--embedding','--pooling','mean','--embd-normalize','2','-ngl','0','--no-webui','--no-warmup','-c','8192','-b','8192','-ub','8192','-np','1','-t','2'],{windowsHide:true,env,cwd:path.dirname(this.runner),stdio:['ignore','ignore','pipe']});
  this.closed=new Promise(resolve=>this.child.once('close',resolve));this.child.once('error',()=>{this.error=true});this.child.stderr.on('data',data=>{this.diagnostics.push(data);this.capabilities.push(data)});
  const deadline=Date.now()+this.startupMs;
  while(Date.now()<deadline) {
   this.signal.throwIfAborted();if(this.error||this.child.exitCode!==null||this.child.signalCode!==null)throw Error('Local embedding fallback exited [runtime='+this.diagnostics.category()+']');
   try {const response=await this.fetchImpl(this.host+'/health',{signal:AbortSignal.any([this.signal,AbortSignal.timeout(Math.min(1000,Math.max(1,deadline-Date.now())))])});if(response.ok){this.reportCapabilities();return}await response.body?.cancel()} catch {this.signal.throwIfAborted()}
   await new Promise(resolve=>setTimeout(resolve,100));
  }
  throw Error('Local embedding fallback startup timed out [runtime='+this.diagnostics.category()+']');
 }
 reportCapabilities(){if(!this.capabilitiesReported){this.capabilitiesReported=true;this.onCapabilities(this.capabilities.snapshot())}}
 async post(route,body) {
  this.signal.throwIfAborted();return this.fetchImpl(this.host+route,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body),signal:AbortSignal.any([this.signal,AbortSignal.timeout(120000)])});
 }
 async embed(input) {
  await this.start();this.signal.throwIfAborted();
  let response=await this.post('/v1/embeddings',{input});let contextLimit=false;
  if(response.status===400){try{contextLimit=(await response.clone().json())?.error?.type==='exceed_context_size_error'}catch{}}
  if(contextLimit){
   await response.body?.cancel();const clipped=await truncateNomicInput(input,(route,body)=>this.post(route,body));
   if(clipped)response=await this.post('/v1/embeddings',{input:clipped});
  }
  if(!response.ok){await response.body?.cancel();throw Error('Local embedding fallback HTTP '+response.status+' [cause='+(contextLimit?'context-limit':'unclassified')+'; runtime='+this.diagnostics.category()+']')}
  const body=await response.json();if(!Array.isArray(body.data)||body.data.length!==input.length)throw Error('Invalid Nomic fallback response');
  const rows=Array(input.length);for(const row of body.data){if(!Number.isInteger(row?.index)||row.index<0||row.index>=rows.length||rows[row.index]!==undefined)throw Error('Invalid Nomic fallback response');rows[row.index]=row.embedding}
  const vectors=embeddingVectors(rows,input.length);
  if(vectors.some(v=>Math.abs(Math.sqrt(v.reduce((n,x)=>n+x*x,0))-1)>0.001))throw Error('Invalid Nomic fallback normalization');
  return vectors;
 }
 async stop() {
  const child=this.child;if(!child)return;this.reportCapabilities();
  if(child.exitCode===null&&child.signalCode===null){child.kill('SIGTERM');let timer;await Promise.race([this.closed,new Promise(resolve=>{timer=setTimeout(resolve,this.stopMs)})]);clearTimeout(timer);if(child.exitCode===null&&child.signalCode===null)child.kill('SIGKILL')}
  let timer;const reaped=await Promise.race([this.closed.then(()=>true),new Promise(resolve=>{timer=setTimeout(()=>resolve(false),this.stopMs)})]);clearTimeout(timer);
  if(!reaped)throw Error('Local embedding fallback did not stop');this.child=null;
 }
}
