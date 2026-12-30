import {test} from 'node:test';
import assert from 'node:assert/strict';
import * as fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import {E5Embedding,E5_IDENTITY,e5Windows,e5MeanNormalize} from './e5-embedding.mjs';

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
