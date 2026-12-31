import {test} from 'node:test';
import assert from 'node:assert/strict';
import * as fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import {E5Embedding,E5_IDENTITY,e5Windows,e5MeanNormalize,e5Resources,e5ThreadCalibration,e5DarwinAvailable,createE5ResourceReader} from './e5-embedding.mjs';

const tokenizer={encode(text,{add_special_tokens=true}={}){const ids=[...text].map(c=>10+c.codePointAt(0));return {ids:add_special_tokens?[0,...ids,2]:ids}}};
test('full E5 token-window coverage, 32-token overlap, prefixes and no silent query clipping',()=>{
 const text='a'.repeat(1200),short=e5Windows(tokenizer,'kort')[0];
 assert.deepEqual(short,tokenizer.encode('passage: kort').ids);
 for(const query of [false,true]){
  const windows=e5Windows(tokenizer,text,query),pre=tokenizer.encode(query?'query: ':'passage: ').ids;
  assert(windows.length>1);assert(windows.every(w=>w.length<=512&&w[0]===0&&w.at(-1)===2));
  const bodies=windows.map(w=>w.slice(pre.length-1,-1));
  const reconstructed=[...bodies[0],...bodies.slice(1).flatMap(w=>w.slice(32))];
  assert.deepEqual(reconstructed,tokenizer.encode(text,{add_special_tokens:false}).ids);
  for(let i=1;i<bodies.length;i++)assert.deepEqual(bodies[i-1].slice(-32),bodies[i].slice(0,32));
 }
 assert.throws(()=>e5Windows(tokenizer,' '),/Invalid E5 text/);
 assert.throws(()=>e5Windows({encode:()=>({ids:[NaN]})},'text'),/Invalid E5 token/);
 assert(E5_IDENTITY.includes('token512-overlap32-maxwindow'));
});
test('mean pooling excludes masked positions and applies L2; shape/NaN/zero outputs fail closed',()=>{
 const data=new Float32Array(3*384);data[0]=3;data[384+1]=4;data[768+2]=9999;
 const v=e5MeanNormalize({dims:[1,3,384],data},3,[1,1,0]);
 assert(Math.abs(v[0]-.6)<1e-8);assert(Math.abs(v[1]-.8)<1e-8);assert.equal(v[2],0);
 assert.throws(()=>e5MeanNormalize({dims:[1,3,768],data},3,[1,1,0]),/Invalid E5 output/);
 assert.throws(()=>e5MeanNormalize({dims:[1,3,384],data:new Float32Array(3*384)},3,[1,1,0]),/normalization/);
 data[0]=NaN;assert.throws(()=>e5MeanNormalize({dims:[1,3,384],data},3,[1,1,0]),/Invalid E5 output/);
});
test('E5 rejects relative paths, pre-aborted setup and disposes native session once',async()=>{
 assert.throws(()=>new E5Embedding({modelRoot:'relative',runtimeRoot:'/tmp'}),/Invalid E5 runtime paths/);
 const c=new AbortController();c.abort();const engine=new E5Embedding({modelRoot:'/absent',runtimeRoot:'/absent',signal:c.signal});
 await assert.rejects(engine.start(),{name:'AbortError'});
 let released=0;engine.session={release:async()=>released++};await engine.close();await engine.close();assert.equal(released,1);
});
test('E5 rejects changed model bytes before loading native code',async()=>{
 const temp=await fs.mkdtemp(path.join(os.tmpdir(),'cod-e5-digest-'));
 try{
  await fs.mkdir(path.join(temp,'onnx'));await fs.writeFile(path.join(temp,'onnx/model_qint8_avx512_vnni.onnx'),'synthetic invalid model bytes');
  const engine=new E5Embedding({modelRoot:temp,runtimeRoot:temp});
  await assert.rejects(engine.start(),/E5 model digest mismatch/);assert.equal(engine.session,undefined);await engine.close();
 }finally{await fs.rm(temp,{recursive:true,force:true})}
});

test('automatic resources scale with CPU and reclaimable memory while reserving headroom',()=>{
 const GiB=1024**3;
 assert.deepEqual(e5Resources({cpus:4,total:8*GiB,available:2*GiB}),{threads:2,rows:8,headroom:.5*GiB});
 assert.equal(e5Resources({cpus:12,total:24*GiB,available:10*GiB}).threads,8);
 assert.equal(e5Resources({cpus:12,total:24*GiB,available:10*GiB}).rows,32);
 assert.equal(e5Resources({cpus:12,total:24*GiB,available:1*GiB}).threads,1);
 assert.equal(e5Resources({cpus:1,total:64*GiB,available:40*GiB}).threads,1);
 for(const values of [{},{cpus:NaN,total:Infinity,available:-1},{cpus:4096,total:1024*GiB,available:1024*GiB}]){
  const policy=e5Resources(values);assert(policy.threads>=1&&policy.threads<=8);assert(policy.rows>=8&&policy.rows<=32);
 }
});
test('calibration measures rather than assuming more threads are faster; releases every candidate',async()=>{
 let clock=0;const closed=[],durations={2:50,4:30,8:40};
 const result=await e5ThreadCalibration({candidates:[2,4,8],open:async n=>n,measure:async n=>{clock+=durations[n]},close:async n=>closed.push(n),now:()=>clock});
 assert.equal(result.threads,4);assert.deepEqual(closed,[2,4,8]);assert.deepEqual(result.tested,[2,4,8]);
});
test('calibration stops at bounded budget and cancellation still releases active session',async()=>{
 let clock=0;const closed=[];
 const result=await e5ThreadCalibration({candidates:[2,4,8],open:async n=>n,measure:async()=>{clock+=2500},close:async n=>closed.push(n),now:()=>clock});
 assert.deepEqual(result.tested,[2]);assert.equal(result.milliseconds,5000);assert.deepEqual(closed,[2]);
 const c=new AbortController();let releases=0;
 await assert.rejects(e5ThreadCalibration({candidates:[2,4],open:async n=>n,measure:async()=>{c.abort()},close:async()=>releases++,check:()=>c.signal.throwIfAborted()}),{name:'AbortError'});assert.equal(releases,1);
});
test('index batches shrink under memory pressure; questions do not run calibration',async()=>{
 const GiB=1024**3,resources={cpus:12,total:24*GiB,available:10*GiB};
 const e=new E5Embedding({modelRoot:'/synthetic-model',runtimeRoot:'/synthetic-runtime',resources});
 let released=0,opened=[];e.session={release:async()=>released++};e.calibrated=true;
 e.openSession=async threads=>{opened.push(threads);return {release:async()=>released++}};
 assert.equal(e.batchRows,32);resources.available=GiB;
 await e.prepareIndex([0,2]);assert.equal(e.threads,1);assert.equal(e.batchRows,8);assert.equal(released,1);assert.deepEqual(opened,[1]);await e.close();
 const q=new E5Embedding({modelRoot:'/synthetic-model',runtimeRoot:'/synthetic-runtime',resources});q.start=async()=>{};q.tokenizer=tokenizer;q.embedTokens=async()=>Array(384).fill(0);
 await q.embedQuery('synthetic question');assert.equal(q.calibrated,false);assert.equal(q.calibration,undefined);
});

test('failed memory-pressure session reopen does not release the old session twice',async()=>{
 let releases=0;const engine=new E5Embedding({modelRoot:'/model',runtimeRoot:'/runtime',resources:{cpus:8,total:8*1024**3,available:1024**3}});
 engine.session={release:async()=>{releases++}};engine.threads=8;engine.start=async()=>{};engine.openSession=async()=>{throw Error('reopen rejected')};
 await assert.rejects(engine.prepareIndex([1,2]),/reopen rejected/);await engine.close();assert.equal(releases,1);assert.equal(engine.session,null);
});

const vmSample='Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free: 100.\nPages inactive: 600000.\nPages speculative: 20.\nPages purgeable: 200000.\n';
test('Darwin available memory includes inactive pages once, uses physical page size and pressure',()=>{
 const total=24*1024**3;assert.equal(e5DarwinAvailable(vmSample,total,1),(100+600000+20)*16384);assert.equal(e5DarwinAvailable(vmSample,total,2),120*16384);assert.equal(e5DarwinAvailable(vmSample,total,4),120*16384);
 assert.equal(e5DarwinAvailable(vmSample.replace('16384','4096'),total,1),600120*4096);
 for(const vm of ['bad',vmSample.replace('Pages inactive: 600000.',''),vmSample.replace('16384','0'),vmSample.replace('600000','9999999999999999999')])assert.equal(e5DarwinAvailable(vm,total,1),null);
 assert.equal(e5DarwinAvailable(vmSample,1024,1),null);assert.equal(e5DarwinAvailable(vmSample,total,3),null);
});
test('Darwin resource reader caches bounded VM probes and falls back conservatively',()=>{
 let clock=0,calls=0,pressure=1;const read=createE5ResourceReader({platform:'darwin',cpus:()=>10,total:()=>24*1024**3,available:()=>154*1024**2,now:()=>clock,run:(file,args)=>{calls++;assert(file==='/usr/bin/vm_stat'||file==='/usr/sbin/sysctl');return file.endsWith('vm_stat')?vmSample:String(pressure)}});
 assert.equal(e5Resources(read()).threads,8);read();assert.equal(calls,2);clock=2001;pressure=2;assert.equal(e5Resources(read()).threads,1);assert.equal(calls,4);
 const failed=createE5ResourceReader({platform:'darwin',cpus:()=>10,total:()=>24*1024**3,available:()=>154*1024**2,run:()=>{throw Error('unavailable')}});assert.equal(failed().available,154*1024**2);
 const linux=createE5ResourceReader({platform:'linux',cpus:()=>4,total:()=>8*1024**3,available:()=>2*1024**3,run:()=>{throw Error('must not probeDarwin')}});assert.equal(linux().available,2*1024**3);
});
test('E5 calibrates longest prepared window without changing vector order',async()=>{
 const e=new E5Embedding({modelRoot:'/model',runtimeRoot:'/runtime',resources:{cpus:8,total:24*1024**3,available:12*1024**3}});e.start=async()=>{};let sample;const seen=[];e.prepareIndex=async ids=>{sample=ids};e.embedTokens=async ids=>{seen.push(ids.length);return [ids.length]};
 const result=await e.embedDocuments(['a','b','c'],[{_e5Tokens:[1,2]},{_e5Tokens:Array(400).fill(1)},{_e5Tokens:Array(50).fill(2)}]);assert.equal(sample.length,400);assert.deepEqual(seen,[2,400,50]);assert.deepEqual(result,[[2],[400],[50]]);
});
test('headroom recovery permits one bounded recalibration and emits numeric diagnostics',async()=>{
 const resources={cpus:10,total:24*1024**3,available:1024**3},events=[];const e=new E5Embedding({modelRoot:'/model',runtimeRoot:'/runtime',resources,onDiagnostic:d=>events.push(d)});e.start=async()=>{};e.session={release:async()=>{}};e.openSession=async threads=>({threads,release:async()=>{}});e.runTokens=async()=>{};
 await e.prepareIndex([1,2]);assert.equal(e.threads,1);assert.equal(e.calibrated,true);resources.available=12*1024**3;await e.prepareIndex(Array(400).fill(1));assert(e.calibration);assert.equal(e.reconsidered,true);assert(e.threads>=2);const outcome=e.calibration;await e.prepareIndex(Array(512).fill(1));assert.equal(e.calibration,outcome);assert(events.length>0);for(const d of events)for(const value of Object.values(d))assert(Number.isFinite(value)&&value>=0);await e.close();
});
