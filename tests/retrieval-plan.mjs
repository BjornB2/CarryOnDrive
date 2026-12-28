import assert from 'node:assert/strict';
import {compoundSearch, nativePassage, budgetCandidates, collectionScores, relaxedSearch, rerankedSelection, boundedVisit, needsLibrary, sourcePresentation, medicalAnswer} from '../web/retrieval-plan.ts';
const descriptions=Array.from({length:140},(_,i)=>String(i));
const calls=[];
const values=await collectionScores(descriptions,async(batch,last)=>{
 calls.push([batch.length,last]);return batch.map(v=>Number(v)===130?1:.1);
});
assert.deepEqual(calls,[[64,false],[64,false],[12,true]]);
assert.equal(values.length,140);assert.equal(values[130],1);
assert.equal(values.map((score,i)=>({score,i})).sort((a,b)=>b.score-a.score)[0].i,130);
assert.equal(await collectionScores(['a','b'],async()=>[.1]),undefined);
assert.equal(await collectionScores(['a'],async()=>[NaN]),undefined);
assert.equal(await collectionScores(['a'],async()=>null),undefined);
const queries=[];
const found=await relaxedSearch(['alpha','beta','gamma'],async query=>{queries.push(query);return {Hits:query==='alpha beta'?['hit']:[]};});
assert.deepEqual(queries,['alpha beta gamma','alpha beta']);assert.equal(found.query,'alpha beta');
const empty=[];
await relaxedSearch(['a','b','c','d'],async query=>{empty.push(query);return {Hits:[]};});
assert.deepEqual(empty,['a b c','a b','a']);
console.log('retrieval plan: batch bounds, global scores, score validation and bounded query relaxation passed');

const candidates=Array.from({length:84},(_,i)=>({id:i,value:i===80?1000:i}));
const sizes=[];
const best=await rerankedSelection(candidates,async(batch,top)=>{
 sizes.push(batch.length);
 return batch.map((item,i)=>({i,value:item.value})).sort((a,b)=>b.value-a.value).slice(0,top).map(item=>item.i);
});
assert.equal(best.length,6);assert.equal(best[0].id,80);
assert.deepEqual(best.map(item=>item.id),[80,83,82,81,79,78]);
assert.ok(sizes.every(size=>size<=12));assert.equal(sizes.length,14);
assert.equal(await rerankedSelection([1,2],async()=>[0,0]),undefined);
assert.equal(await rerankedSelection([1,2],async()=>[0]),undefined);
console.log('all-hit tournament: late candidate retained, global model order and RPC bounds passed');

const visited=[];
let active=0, maximum=0;
await boundedVisit(Array.from({length:105},(_,i)=>i),2,async value=>{
 active++;maximum=Math.max(maximum,active);await new Promise(resolve=>setImmediate(resolve));visited.push(value);active--;
});
assert.equal(visited.length,105);assert.equal(new Set(visited).size,105);assert.ok(visited.includes(104));assert.equal(maximum,2);
console.log('all-index scheduling: every eligible index visited once, concurrency bounded to two');

// Exercise the predicate used directly by the ordinary auto retrieval route.
assert.equal(needsLibrary('Hoe hoog is de Bavo kerk in Haarlem?', true),true);
assert.equal(needsLibrary('When should I start tomatoes in my garden?', true),true);
assert.equal(needsLibrary('Hallo!', true),false);
assert.equal(needsLibrary('Thank you.', true),false);
assert.equal(needsLibrary('Schrijf een gedicht over een tuin.', true),false);
assert.equal(needsLibrary('???',false),false);
const refs=[{ID:'first'},{ID:'second'}];
let presentation=sourcePresentation('auto',refs,false,[]);
assert.deepEqual(presentation.shown,refs);assert.deepEqual(presentation.illustrated,[]);assert.equal(presentation.consulted,true);
presentation=sourcePresentation('auto',refs,false,[refs[1]]);
assert.equal(presentation.shown.indexOf(refs[1])+1,2);
assert.deepEqual(presentation.illustrated,[refs[1]]);
assert.deepEqual(sourcePresentation('medical-document-links',refs,true,[]).shown,[]);
assert.equal(sourcePresentation('medical-documents',refs,false,[]).consulted,false);
console.log('ordinary auto retrieval predicate and honest stable context-source display passed');

for(const marker of ['**Medische AI-informatie**','**Medical AI information**']) {
  const answer=marker+' — Fixed backend warning.\n\nAnswer';
  assert.equal(medicalAnswer(answer),true);
  assert.equal(medicalAnswer('  '+answer),true);
  assert.deepEqual(sourcePresentation('auto',refs,false,[refs[0]],answer).illustrated,[]);
  assert.deepEqual(sourcePresentation('auto',refs,false,[refs[0]],answer).shown,refs);
}
assert.equal(medicalAnswer('An ordinary answer.'),false);
console.log('Persisted server medical prefixes suppress automatic galleries without hiding context sources.');

const manyHits=Array.from({length:400},(_,i)=>({ID:'collection-'+(i%8),Path:String(i),order:i}));
manyHits.push({ID:'late-archive',Path:'main',order:400});
manyHits.splice(20,0,{...manyHits[0],order:-1});
const budgeted=budgetCandidates(manyHits);
assert.equal(budgeted.length,128);
assert(budgeted.some(ref=>ref.ID==='late-archive'),'late archive gets its best-hit reservation');
assert.equal(budgeted.filter(ref=>ref.ID===manyHits[0].ID && ref.Path===manyHits[0].Path).length,1);
assert.equal(budgeted[0],manyHits[0],'stable dedup retains first ranked hit');
assert(budgeted.every((ref,i)=>i===0 || budgeted[i-1].order<ref.order),'output keeps existing ranked order');
assert.deepEqual(budgetCandidates(manyHits),budgeted,'selection deterministic');
const small=manyHits.slice(0,12);assert.deepEqual(budgetCandidates(small),small);
const broad=Array.from({length:128},(_,i)=>({ID:'source-'+i,Path:'best'}));
assert.deepEqual(budgetCandidates([...broad,...manyHits]),broad,'all 128 sources retain best hit within cap');
assert.equal(budgetCandidates([...broad,{ID:'overflow',Path:'best'}]).length,128);
console.log('Cross-encoder budget: max128, best hit per source, stable order and path dedup passed.');

const literalWindows=['First literal source sentence.','Second source sentence with target.','Third literal source sentence.'];
assert.equal(nativePassage(literalWindows,text=>text.includes('target')?2:1),literalWindows[1]);
assert.equal(nativePassage(literalWindows,()=>1),literalWindows[0]);
assert.equal(nativePassage([...Array(12).fill('literal'), 'target'],text=>text==='target'?9:1),'literal');
assert.equal(nativePassage([],()=>1),'');
const cancelled=new AbortController();cancelled.abort();
assert.throws(()=>nativePassage(literalWindows,()=>1,cancelled.signal),{name:'AbortError'});
console.log('Native literal selection: existing-score order, max12 windows and cancellation passed.');

const compoundCalls=[];
const originalHits={Hits:[{Path:'original'},{Path:'shared'}]};
const merged=await compoundSearch(['water','pomp','plaats','ignored'],originalHits,async query=>{compoundCalls.push(query);return {Hits:[{Path:'shared'},{Path:'compound'}]};});
assert.deepEqual(compoundCalls,['waterpomp plaats']);
assert.deepEqual(merged.Hits.map(h=>h.Path),['original','shared','compound']);
assert.deepEqual(await compoundSearch(['water','pomp'],originalHits,async()=>{throw Error('offline')}),originalHits);
assert.equal((await compoundSearch(['water','pomp'],{Hits:Array.from({length:30},(_,i)=>({Path:'a'+i}))},async()=>({Hits:Array.from({length:30},(_,i)=>({Path:'b'+i}))}))).Hits.length,24);
assert.throws(()=>cancelled.signal.throwIfAborted(),{name:'AbortError'});
await assert.rejects(compoundSearch(['water','pomp'],originalHits,async()=>({Hits:[]}),cancelled.signal),{name:'AbortError'});
console.log('Single compound query: generic spelling, merge dedup, native hit caps and failure/abort preservation passed.');

const lateVariant=await compoundSearch(['water','pomp'],{Hits:Array.from({length:25},(_,i)=>({Path:'native'+i}))},async()=>({Hits:Array.from({length:12},(_,i)=>({Path:'variant'+i}))}));
assert(lateVariant.Hits.slice(0,12).some(hit=>hit.Path==='variant3'),'fourth variant survives a first12 consumer with25 original hits');
assert.deepEqual(lateVariant.Hits.filter(hit=>hit.Path.startsWith('native')).map(hit=>hit.Path),Array.from({length:12},(_,i)=>'native'+i));
console.log('Native and compound hit orders interleaved before any downstream cap.');
