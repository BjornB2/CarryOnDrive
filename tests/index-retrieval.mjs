import assert from 'node:assert/strict';
import {indexFirstSources} from '../web/retrieval-plan.ts';
const source=(ID,Path)=>({ID,Path,Text:ID+Path});
let nativeCalls=0;
// Tomato question: the existing document classifier rejected fracture hits.
const tomatoes=await indexFirstSources(async()=>({refs:[],partial:true}),async()=>{nativeCalls++;return {refs:[source('garden','tomato')],failed:0};});
assert.equal(nativeCalls,1);assert.equal(tomatoes.refs[0].ID,'garden');assert.equal(tomatoes.indexed,false);
// Femur question: directly relevant topic context is sufficient even with partial coverage.
const femur=await indexFirstSources(async()=>({refs:[source('med','femur'),source('med','fracture'),source('med','aid'),source('med','fourth')],partial:true}),async()=>{nativeCalls++;return {refs:[]};});
assert.equal(nativeCalls,1);
assert.deepEqual(femur.refs.map(r=>r.Path),['femur','fracture','aid','fourth']);
assert.equal(femur.indexed,true);assert.ok(femur.refs.length<=6);
await indexFirstSources(async()=>({refs:[source('all','complete')],partial:false}),async()=>{throw Error('complete index must not trigger native fanout');});
const abort=new AbortController();abort.abort();
await assert.rejects(indexFirstSources(async()=>{throw Error('request aborted');},async()=>{throw Error('must not fallback after cancellation');},abort.signal),{name:'AbortError'});
console.log('Index scheduling: unrelated-topic rejection falls back, direct partial context skips native search, complete coverage avoids fanout, cancellation preserved.');
