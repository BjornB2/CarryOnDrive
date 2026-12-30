import assert from 'node:assert/strict';
import {test} from 'node:test';
import {createHash} from 'node:crypto';
import * as fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import {execFile} from 'node:child_process';
import {promisify} from 'node:util';
import {IndexBatch} from './index-batch.mjs';

const exec=promisify(execFile),vector=[1,...Array(767).fill(0)];
const sha=text=>createHash('sha1').update(text).digest('hex');
const row=i=>({id:'stable-'+i,source_id:'source',path:'page-'+i,title:'Fixture',text:'Fictional unchanged text '+i});
const state=(cursor,chunks=cursor,offset=0,read=cursor)=>({fingerprint:'original-source-fingerprint',cursor,chunk_offset:offset,read,chunks,complete:false});
const persisted=checkpoint=>{const out={...checkpoint};delete out.section_hashes;return out};

test('small articles share batches; completed sections and last cursor remain atomic',async()=>{
 const commits=[],embeddings=[],reports=[];
 const batch=new IndexBatch({embed:async texts=>{embeddings.push(texts);return texts.map(()=>vector)},commit:async(rows,checkpoint)=>{commits.push({rows,checkpoint});return {state:persisted(checkpoint)}},committed:s=>reports.push(s)});
 for(let i=0;i<10;i++)await batch.add(row(i),state(i+1),[sha(row(i).text)],1);
 assert.deepEqual(embeddings.map(b=>b.length),[8]);assert.equal(reports.at(-1).cursor,8);
 assert(batch.hasSection(sha(row(9).text)));assert(!batch.hasSection(sha(row(0).text)));
 await batch.flush({...state(10),complete:true});
 assert.deepEqual(embeddings.map(b=>b.length),[8,2]);assert.equal(commits.length,2);
 assert.equal(commits[0].checkpoint.cursor,8);assert.equal(commits[0].checkpoint.section_hashes.length,8);
 assert.equal(commits[1].checkpoint.cursor,10);assert.equal(commits[1].checkpoint.section_hashes.length,2);
 assert.equal(commits[1].checkpoint.complete,true);assert.equal(reports.at(-1).chunks,10);
 assert.deepEqual(commits.flatMap(c=>c.rows.map(r=>({...r,embedding:undefined}))),Array.from({length:10},(_,i)=>({...row(i),embedding:undefined})));
});

test('metadata-only advances are bounded and do not invent embeddings',async()=>{
 const commits=[];const batch=new IndexBatch({embed:async()=>{throw Error('No text to embed')},commit:async(rows,s)=>{commits.push({rows,s});return {state:persisted(s)}}});
 for(let i=0;i<128;i++)await batch.advance(state(i+1,0,0,0));
 assert.equal(commits.length,1);assert.deepEqual(commits[0].rows,[]);assert.equal(commits[0].s.cursor,128);
});

test('cancel after embedding but before commit leaves durable checkpoint untouched',async()=>{
 const controller=new AbortController();let writes=0;
 const batch=new IndexBatch({check:()=>controller.signal.throwIfAborted(),embed:async texts=>{controller.abort();return texts.map(()=>vector)},commit:async()=>{writes++;throw Error('Unexpected write')}});
 for(let i=0;i<7;i++)await batch.add(row(i),state(i+1),[sha(row(i).text)],1);
 await assert.rejects(batch.add(row(7),state(8),[sha(row(7).text)],1),e=>e.name==='AbortError');assert.equal(writes,0);
});

test('failed atomic write does not report uncommitted progress',async()=>{
 let progress=0;const batch=new IndexBatch({embed:async texts=>texts.map(()=>vector),commit:async()=>{throw Error('Disk fixture failure')},committed:()=>progress++});
 for(let i=0;i<7;i++)await batch.add(row(i),state(i+1),[sha(row(i).text)],1);
 await assert.rejects(batch.add(row(7),state(8),[sha(row(7).text)],1),/Disk fixture failure/);assert.equal(progress,0);assert.equal(batch.rows.length,8);
});

const helper=process.env.COD_SQLITE_HELPER;
test('actual SQLite helper: old v1 partial checkpoint, interrupted batch resume and read-only query',{skip:!helper},async()=>{
 const temp=await fs.mkdtemp(path.join(os.tmpdir(),'cod-index-batch-sqlite-'));
 try{
  const db=path.join(temp,'original-v1.sqlite'),input=path.join(temp,'input.jsonl'),checkpoint=path.join(temp,'state.json');
  async function command(args){return JSON.parse((await exec(helper,args)).stdout)}
  async function commit(rows,s){await fs.writeFile(input,rows.map(r=>JSON.stringify(r)).join('\n')+(rows.length?'\n':''));await fs.writeFile(checkpoint,JSON.stringify(s));return command(['-mode','upsert','-db',db,'-dims','768','-model','unchanged-nomic-identity','-input',input,'-state',checkpoint])}
  // This is the unchanged old worker's mid-article checkpoint format.
  await commit(Array.from({length:5},(_,i)=>({...row(i),embedding:vector})),state(0,5,5,0));
  let durable=(await command(['-mode','status','-db',db])).state;
  assert.equal(durable.chunk_offset,5);
  let calls=0;
  const interrupted=new IndexBatch({embed:async texts=>{if(++calls===2)throw Error('Interrupted embedding fixture');return texts.map(()=>vector)},commit,committed:s=>durable=s});
  // Twenty chunks in one article; first resumed batch commits offset13.
  await assert.rejects(async()=>{for(let i=5;i<20;i++)await interrupted.add(row(i),state(i===19?1:0,i+1,i===19?0:i+1,i===19?1:0),i===19?[sha('complete article')]:[],i===19?1:0);await interrupted.flush({...state(1,20,0,1),complete:true})},/Interrupted embedding fixture/);
  const afterStop=await command(['-mode','status','-db',db]);assert.equal(afterStop.rows,13);assert.equal(afterStop.state.cursor,0);assert.equal(afterStop.state.chunk_offset,13);assert.equal(afterStop.state.chunks,13);
  const resumed=new IndexBatch({embed:async texts=>texts.map(()=>vector),commit,committed:s=>durable=s});
  for(let i=13;i<20;i++)await resumed.add(row(i),state(i===19?1:0,i+1,i===19?0:i+1,i===19?1:0),i===19?[sha('complete article')]:[],i===19?1:0);
  await resumed.flush({...state(1,20,0,1),complete:true});
  const done=await command(['-mode','status','-db',db]);assert.equal(done.rows,20);assert.equal(done.state.complete,true);assert.equal(done.state.cursor,1);assert.equal(done.state.chunk_offset,0);
  const hashFile=path.join(temp,'hashes.json');await fs.writeFile(hashFile,JSON.stringify([sha('complete article')]));const seen=await command(['-mode','status','-db',db,'-input',hashFile]);assert.deepEqual(seen.seen_section_hashes,[sha('complete article')]);
  const before=await fs.readFile(db),query=path.join(temp,'query.json');await fs.writeFile(query,JSON.stringify(vector));const found=await command(['-mode','query','-db',db,'-query',query,'-k','6','-repeat','0']);assert(found.hits.length>0);assert.deepEqual(await fs.readFile(db),before,'query changed an existing v1 index');
 }finally{await fs.rm(temp,{recursive:true,force:true})}
});
