import {test} from 'node:test';
import assert from 'node:assert/strict';
import * as fs from 'node:fs/promises';
import path from 'node:path';
import os from 'node:os';
import {spawn} from 'node:child_process';
import {LocalEmbeddingRunner,embeddingFallbackEligible,embeddingVectors,truncateNomicInput} from './embedding-runner.mjs';
test('fallback excludes abort, client errors, missing and relative runners',()=>{
 const c=new AbortController();for(const n of [500,502,503])assert(embeddingFallbackEligible({embeddingHTTPStatus:n},process.execPath,c.signal));for(const n of [400,401,404,429,504,undefined])assert(!embeddingFallbackEligible({embeddingHTTPStatus:n},process.execPath,c.signal));assert(!embeddingFallbackEligible({embeddingHTTPStatus:500},'relative',c.signal));c.abort();assert(!embeddingFallbackEligible({embeddingHTTPStatus:500},process.execPath,c.signal));assert.throws(()=>embeddingVectors([[1,2]],1));assert.throws(()=>embeddingVectors([Array(768).fill(NaN)],1));
});
test('real loopback runner: CPU args, persistent multi-input, invalid results, cancellation and reaping',async()=>{
 const temp=await fs.mkdtemp(path.join(os.tmpdir(),'cod-embedding-fallback-'));let child,starts=0,argsSeen;
 const fixture=path.join(temp,'server.mjs');await fs.writeFile(fixture,`import http from 'node:http';const args=process.argv.slice(2);http.createServer(async(req,res)=>{if(req.url==='/health'){res.end('{}');return}let raw='';for await(const c of req)raw+=c;const input=JSON.parse(raw).input;const vector=()=>[1,...Array(767).fill(0)];let data=input.map((_,index)=>({index,embedding:vector()})).reverse();if(input[0]==='duplicate')data=[{index:0,embedding:vector()},{index:0,embedding:vector()}];if(input[0]==='normalization')data[0].embedding=Array(768).fill(0);if(input[0]==='dimension')data[0].embedding=[1];if(input[0]==='count')data=[];res.end(JSON.stringify({data}));}).listen(Number(args[args.indexOf('--port')+1]),'127.0.0.1');`);
 const c=new AbortController();const runner=new LocalEmbeddingRunner({runner:process.execPath,model:fixture,signal:c.signal,stopMs:200,spawnImpl:(exe,args,opts)=>{starts++;argsSeen=args;child=spawn(exe,[fixture,...args],opts);return child}});
 try{assert.equal((await runner.embed(['one','two'])).length,2);assert.equal((await runner.embed(['next'])).length,1);assert.equal(starts,1);for(const [flag,value]of [['--pooling','mean'],['--embd-normalize','2'],['-ngl','0'],['-c','8192'],['-ub','8192'],['-np','1']])assert.equal(argsSeen[argsSeen.indexOf(flag)+1],value);assert(argsSeen.includes('--embedding'));for(const input of [['duplicate','two'],['normalization'],['dimension'],['count']])await assert.rejects(runner.embed(input),/Invalid Nomic/);c.abort();await assert.rejects(runner.embed(['cancel']),{name:'AbortError'});}finally{await runner.stop();await fs.rm(temp,{recursive:true,force:true})}assert(child.exitCode!==null||child.signalCode!==null);
});
test('cancelled startup stays bounded and reaps owned child',async()=>{
 const c=new AbortController();let child;const runner=new LocalEmbeddingRunner({runner:process.execPath,model:process.execPath,signal:c.signal,stopMs:200,spawnImpl:(exe,_args,opts)=>{child=spawn(exe,['-e','setInterval(()=>{},1000)'],opts);return child}});setTimeout(()=>c.abort(),100);try{await assert.rejects(runner.embed(['unused']),{name:'AbortError'})}finally{await runner.stop()}assert(child.exitCode!==null||child.signalCode!==null);
});

test('Ollama-compatible context retry clips content only, preserves short input, and rejects invalid tokenizer results',async()=>{
 const calls=[];const post=async(route,body)=>{calls.push({route,body});return Response.json(route==='/tokenize'?{tokens:Array.from({length:body.content==='long'?3004:20},(_,i)=>i)}:{content:'decoded2046'})};
 assert.deepEqual(await truncateNomicInput(['short','long'],post),['short','decoded2046']);assert.equal(calls[2].route,'/detokenize');assert.equal(calls[2].body.tokens.length,2046);assert.equal(calls[2].body.tokens.at(-1),2045);assert.equal(await truncateNomicInput(['short'],post),null);await assert.rejects(truncateNomicInput(['bad'],async()=>Response.json({tokens:[-1]})),/Invalid Nomic/);
});
