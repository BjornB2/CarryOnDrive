import {test} from 'node:test';
import assert from 'node:assert/strict';
import {embeddingCapabilities,embeddingPerformance} from './embedding-performance.mjs';
test('capability diagnostics contain only explicitly observed allowlisted values',()=>{
 const cap=embeddingCapabilities();assert.deepEqual(cap.snapshot(),{});
 const source='load_backend: loaded CPU backend from /home/PRIVATE/libggml-cpu-haswell.so\nsystem_info: n_threads = 2 (n_threads_batch = 2) / 4 | CPU : AVX2 = 1 | FMA = 0 | BLAS = 0 |\nsrv load_model: initializing, n_slots = 1, n_ctx_slot = 2048\n';
 for(let i=0;i<source.length;i+=7)cap.push(source.slice(i,i+7));assert.deepEqual(cap.snapshot(),{Backend:'haswell',AVX2:true,FMA:false,BLAS:false,Threads:2,Context:2048});assert(!JSON.stringify(cap.snapshot()).includes('PRIVATE'));
 cap.push('arbitrary prompt AVX2 = 0 n_threads = 16 n_ctx_slot = 99\nload_backend: loaded CPU backend from /private/libggml-cpu-secret.so\n');assert.equal(cap.snapshot().AVX2,true);assert.equal(cap.snapshot().Threads,2);assert.equal(cap.snapshot().Context,2048);assert.equal(cap.snapshot().Backend,'haswell');
 const unknown=embeddingCapabilities();unknown.push('backend unavailable\n');assert.deepEqual(unknown.snapshot(),{});
});
test('performance counters throttle periodic events, include final counters and exclude failed passages',()=>{
 const messages=[];let now=0;const p=embeddingPerformance({emit:x=>messages.push(x),now:()=>now});
 p.embedding(12,2);p.commit(3);assert.equal(messages.length,0);now=60000;p.embedding(20,4);assert.equal(messages.length,1);assert.deepEqual(messages[0],{Stage:'prepare',Diagnostic:'embedding-performance',Performance:{Engine:'llama-cpu',EmbeddingMS:32,CommitMS:3,Batches:2,Passages:6}});
 now=60001;p.embedding(5,8,false);p.commit(4);assert.equal(messages.length,1);p.finish();assert.equal(messages.length,2);assert.deepEqual(messages[1].Performance,{Engine:'llama-cpu',EmbeddingMS:37,CommitMS:7,Batches:2,Passages:6});p.finish();assert.equal(messages.length,2);
 const untouched=[];embeddingPerformance({emit:x=>untouched.push(x)}).finish();assert.deepEqual(untouched,[]);
});
test('final summary also appears after an immediately preceding periodic record',()=>{
 const messages=[];let now=0;const p=embeddingPerformance({emit:x=>messages.push(x),now:()=>now});now=60000;p.embedding(1,1);p.finish();assert.equal(messages.length,2);assert.deepEqual(messages[0],messages[1]);
});
