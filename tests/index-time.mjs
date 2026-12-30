import assert from 'node:assert/strict';
import {summarizeIndex,indexTimeSummary,roughIndexTime,indexFinishTime,timeLeft,finishTime} from '../web/index-time.ts';
const small={State:'complete',WorkChunks:100,Indexed:10,Total:10,Chunks:100};
const large={State:'running',WorkChunks:900,Indexed:50,Total:100,Chunks:450,EstimateSeconds:90};
const topic={...large,Scope:'topic',State:'partial',WorkChunks:1000,EstimateSeconds:100};
assert.deepEqual(summarizeIndex([small,large]),{complete:1,percentage:55,seconds:90,missing:0,provisional:0,lowSeconds:90,highSeconds:90});
assert.equal(summarizeIndex([topic]).percentage,0);
assert.deepEqual(summarizeIndex([small,large,topic]),{complete:1,percentage:27,seconds:190,missing:0,provisional:0,lowSeconds:190,highSeconds:190});
assert.equal(summarizeIndex([]).percentage,0);
assert.equal(summarizeIndex([small]).percentage,100);
assert.equal(summarizeIndex([{...large,Indexed:100}]).percentage,99);
assert.equal(timeLeft(3660,true),'1 u 1 min');
assert.match(finishTime(3600,true,new Date(2026,0,1,23,30)),/2 jan.*00:30/);
assert.match(finishTime(900,true,new Date(2026,0,1,12,30)),/12:45/);
console.log('PASS index totals, partial, rollover, weighting');

const provisional={...large,Calibrated:false,EstimateLowSeconds:30,EstimateHighSeconds:180};
const mixed=summarizeIndex([small,provisional,{...topic,EstimateSeconds:0}]);
assert.equal(mixed.provisional,2);assert.equal(mixed.missing,0);assert.equal(mixed.seconds,290);
assert.equal(indexTimeSummary(mixed,true).label,'± 5 minuten');
assert.deepEqual(Object.keys(indexTimeSummary(mixed,true)),['label']);
assert.equal(indexTimeSummary(summarizeIndex([provisional]),false).label,'± 2 minutes');
assert.equal(indexTimeSummary(summarizeIndex([{...large,EstimateSeconds:Infinity}]),false).label,'Measuring speed…');
assert.equal(timeLeft(3*86400,true),'3 d');
console.log('PASS provisional totals, explicit unknown subset and multi-day durations');

assert.equal(roughIndexTime(11*3600+27*60,true),'12 uur');
assert.equal(roughIndexTime(46*86400+3600,true),'47 dagen');
assert.equal(roughIndexTime(7000*86400,true),'7.000 dagen');
assert.equal(roughIndexTime(22*60,true),'25 minuten');
assert.match(indexFinishTime(11*3600+27*60,true,new Date(2026,0,1,12,10)),/00:00/);
console.log('PASS single rounded estimate with days as highest unit and rounded finish time');

const earlyKnown={...large,Model:'e5-small',Calibrated:false,EstimateSeconds:120};
const earlyUnknown={...large,Model:'e5-small',State:'pending',Indexed:0,Chunks:0,WorkChunks:1800,EstimateSeconds:0};
const earlyTotal=summarizeIndex([earlyKnown,earlyUnknown]);
assert.equal(earlyTotal.missing,0);assert.equal(earlyTotal.seconds,600);assert.equal(earlyTotal.provisional,2);
assert.equal(indexTimeSummary(earlyTotal,true).label,'± 10 minuten');
// Never borrow an incompatible embedding model's throughput, or pretend an
// explicitly unsupported/no-text source has acquired a processing rate.
assert.equal(summarizeIndex([earlyKnown,{...earlyUnknown,Model:'nomic'}]).missing,1);
assert.equal(summarizeIndex([earlyKnown,{...earlyUnknown,State:'no-text'}]).missing,1);
assert.equal(indexTimeSummary(summarizeIndex([earlyUnknown]),true).label,'Snelheid meten…');
for(const value of [NaN,Infinity,-Infinity,-5]){
 const malformed=summarizeIndex([{...large,WorkChunks:value,Indexed:value,Chunks:value,Total:value,EstimateSeconds:value}]);
 assert(Number.isFinite(malformed.percentage));assert.equal(malformed.seconds,0);assert.equal(malformed.missing,1);
}
assert.equal(timeLeft(Infinity,true),'0 min');assert.equal(finishTime(Infinity,true),'');assert.equal(indexFinishTime(1e100,true),'');
assert.match(roughIndexTime(800*86400,false),/800 days/);
console.log('PASS early rough totals, embedding-model isolation, unsupported sources and nonfinite guards');

assert.equal(indexTimeSummary(summarizeIndex([earlyKnown,{...earlyUnknown,Model:'nomic'}]),true).label,'≥ 2 minuten');
assert.equal(indexTimeSummary({...earlyTotal,seconds:90001,missing:1},true).label,'≥ 1 dag');
console.log('PASS known subtotal remains visible while another model baseline is still unknown');
