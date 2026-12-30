// Actual worker + actual SQLite helper; native archive/model backends are
// synthetic adapters. No real model, user document or existing index is used.
import assert from 'node:assert/strict';
import {test} from 'node:test';
import {createHash} from 'node:crypto';
import * as fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import {spawn,execFile} from 'node:child_process';
import {promisify} from 'node:util';
const exec=promisify(execFile),helper=process.env.COD_SQLITE_HELPER;
const hash=text=>createHash('sha256').update(text).digest('hex');

async function fixture(){
 const temp=await fs.mkdtemp(path.join(os.tmpdir(),'cod-worker-index-batch-'));
 for(const name of ['worker.mjs','e5-embedding.mjs','index-batch.mjs','embedding-diagnostics.mjs','embedding-runner.mjs','embedding-performance.mjs'])await fs.copyFile(new URL(name,import.meta.url),path.join(temp,name));
 const payload='synthetic local embedding model adapter',digest=hash(payload);
 const workerFile=path.join(temp,'worker.mjs');let worker=await fs.readFile(workerFile,'utf8');
 assert(worker.includes("digest='970aa74c0a90ef7482477cf803618e776e173c007bf957f635f1015bfcfef0e6'"));
 assert(worker.includes('stat.size<200000000'));
 worker=worker.replace("digest='970aa74c0a90ef7482477cf803618e776e173c007bf957f635f1015bfcfef0e6'",`digest='${digest}'`).replace('stat.size<200000000','stat.size<1');await fs.writeFile(workerFile,worker);
 const native=path.join(temp,'node_modules/@openzim/libzim');await fs.mkdir(native,{recursive:true});await fs.writeFile(path.join(native,'package.json'),JSON.stringify({name:'@openzim/libzim',type:'module',exports:'./index.mjs'}));await fs.writeFile(path.join(native,'index.mjs'),'export class Archive{constructor(){throw Error("Unexpected archive access")}}');
 await fs.writeFile(path.join(temp,'extractor.mjs'),`import {createHash} from 'node:crypto';export class ZIMExtractionService{};export class TokenChunker{static async create(){return new TokenChunker()}async chunk(text){return [{text}]}};export function extractStructuredContent(){throw Error('Unexpected extraction')};export function chunkTextHash(text){return createHash('sha1').update(text).digest('hex')};export function dedupeZimChunks(sections,seen){return {kept:sections.map(chunk=>({chunk,hash:chunkTextHash(chunk.text)})).filter(s=>!seen.has(s.hash))}};`);
 const modelRoot=path.join(temp,'models');await fs.mkdir(path.join(modelRoot,'blobs'),{recursive:true});await fs.writeFile(path.join(modelRoot,'blobs','sha256-'+digest),payload);
 const backend=path.join(temp,'ollama');await fs.mkdir(backend);
 const executable=path.join(backend,process.platform==='win32'?'ollama.exe':'ollama');
 await fs.writeFile(executable,`#!/usr/bin/env node
const http=require('node:http'),fs=require('node:fs');
fs.appendFileSync(process.env.COD_SERVER_PIDS,String(process.pid)+'\\n');
const where=new URL('http://'+process.env.OLLAMA_HOST);
http.createServer((req,res)=>{if(req.url==='/api/version'){res.end(JSON.stringify({version:'synthetic-fixture'}));return}let raw='';req.on('data',c=>raw+=c);req.on('end',()=>{const q=JSON.parse(raw);fs.appendFileSync(process.env.COD_EMBED_EVENTS,JSON.stringify({count:q.input.length,text:q.input})+'\\n');if(process.env.COD_FIXTURE_FAIL==='1'&&q.input.some(s=>s.includes('FAIL_MARKER'))){res.writeHead(503);res.end('fixture interrupted');return}res.end(JSON.stringify({embeddings:q.input.map(()=>[1,...Array(767).fill(0)])}))})}).listen(Number(where.port),where.hostname);
`,{mode:0o700});
 const file=path.join(temp,'fixture-source.pdf');await fs.writeFile(file,'Synthetic source identity, not a document to extract');const st=await fs.stat(file,{bigint:true});
 const pages=Array.from({length:20},(_,i)=>'Different fictional article '+i+(i===8?' FAIL_MARKER':'')+' with local fixture content.');pages.splice(2,0,pages[0]);pages.push(pages[0]);
 const cache=path.join(temp,'text-cache.json');await fs.writeFile(cache,JSON.stringify(pages));
 const source={ID:'fixture-source',File:file,Fingerprint:hash('fixture-source\0'+st.size+'\0'+st.mtimeNs),Format:'PDF',Title:'Fixture source',CacheFile:cache};
 const request={Operation:'index',Sources:[source],DBDir:path.join(temp,'index'),Helper:helper,ModelRoot:modelRoot};
 const events=path.join(temp,'embed-events.jsonl'),pids=path.join(temp,'backend-pids');await fs.writeFile(events,'');await fs.writeFile(pids,'');
 async function run(value=request,{fail=false,signalAtCursor}={}){
  const rf=path.join(temp,'request.json');await fs.writeFile(rf,JSON.stringify(value));
  return new Promise((resolve,reject)=>{
   const child=spawn(process.execPath,[workerFile,'--request',rf],{env:{...process.env,CARRYON_INDEX_JOB:'0',COD_FIXTURE_FAIL:fail?'1':'0',COD_EMBED_EVENTS:events,COD_SERVER_PIDS:pids},stdio:['ignore','pipe','pipe']});let out='',err='',sent=false;
   const timer=setTimeout(()=>{child.kill('SIGKILL');reject(Error('worker fixture timeout'))},30000);
   child.stdout.on('data',c=>{out+=c;if(signalAtCursor&&!sent){for(const line of out.split('\n').slice(0,-1)){const m=JSON.parse(line);if(m.Cursor===9&&m.Complete===false){sent=true;child.kill(signalAtCursor);break}}}});
   child.stderr.on('data',c=>err+=c);child.once('error',reject);child.once('close',(code,signal)=>{clearTimeout(timer);resolve({code,signal,messages:out.trim().split('\n').filter(Boolean).map(JSON.parse),err})});
  });
 }
 const db=path.join(request.DBDir,hash(source.ID)+'.sqlite');
 async function status(){return JSON.parse((await exec(helper,['-mode','status','-db',db])).stdout)}
 async function cleanup(){
  for(const pid of (await fs.readFile(pids,'utf8')).trim().split('\n').filter(Boolean)){try{process.kill(Number(pid),'SIGTERM')}catch(e){if(e.code!=='ESRCH')throw e}}
  await fs.rm(temp,{recursive:true,force:true});
 }
 return {run,request,source,db,status,events,cleanup};
}

test('actual worker batches small articles, resumes failed inference, dedupes pending sections and preserves finished index',{skip:!helper||process.platform==='win32'},async()=>{
 const f=await fixture();
 try{
  const interrupted=await f.run(f.request,{fail:true});assert.equal(interrupted.code,1);const partial=await f.status();assert.equal(partial.rows,8);assert.equal(partial.state.cursor,9);assert.equal(partial.state.read,9);assert.equal(partial.state.chunks,8);
  const result=await f.run();assert.equal(result.code,0,result.err);const done=await f.status();assert.equal(done.rows,20);assert.equal(done.state.read,22);assert.equal(done.state.cursor,22);assert.equal(done.state.complete,true);
  const counts=(await fs.readFile(f.events,'utf8')).trim().split('\n').map(s=>JSON.parse(s).count);assert.deepEqual(counts,[8,8,8,4]);
  const before=await fs.readFile(f.db),events=await fs.readFile(f.events);const already=await f.run();assert.equal(already.code,0);assert.deepEqual(await fs.readFile(f.db),before,'completed index rewritten');assert.deepEqual(await fs.readFile(f.events),events,'completed source re-embedded');
  const query=await f.run({...f.request,Operation:'query',Query:'Find local fictional content'});assert.equal(query.code,0);assert(query.messages.some(m=>m.Hits?.length));assert.deepEqual(await fs.readFile(f.db),before,'query changed an existing index');
 }finally{await f.cleanup()}
});

for(const signal of ['SIGTERM','SIGKILL'])test('actual worker '+signal+' retains last atomic checkpoint and resumes',{skip:!helper||process.platform==='win32'},async()=>{
 const f=await fixture();
 try{
  const stopped=await f.run(f.request,{signalAtCursor:signal});if(signal==='SIGTERM')assert(stopped.messages.some(m=>m.Stage==='stopped'));else assert.equal(stopped.signal,'SIGKILL');
  const partial=await f.status();assert.equal(partial.rows,8);assert.equal(partial.state.cursor,9);assert.equal(partial.state.chunk_offset,0);
  const resumed=await f.run();assert.equal(resumed.code,0,resumed.err);const done=await f.status();assert.equal(done.rows,20);assert.equal(done.state.cursor,22);assert.equal(done.state.read,22);assert.equal(done.state.complete,true);
 }finally{await f.cleanup()}
});
