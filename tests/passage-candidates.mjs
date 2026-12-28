import assert from 'node:assert/strict';
import {passageCandidates} from '../web/passage-candidates.ts';
assert.deepEqual(passageCandidates(''), []);
assert.deepEqual(passageCandidates('A short source.'), ['A short source.']);
const text='é🙂漢 ordinary source\n'.repeat(350);
const chunks=passageCandidates(text);
assert(chunks.length > 1 && chunks.length <= 12);
for (const chunk of chunks) {
  assert(text.includes(chunk), 'every passage must be a literal source substring');
  assert(!chunk.includes('\ufffd'), 'never split a UTF-8 code point');
  assert(new TextEncoder().encode(chunk).length<=1800);
}
for(let i=1;i<chunks.length;i++) assert(chunks[i-1].includes(chunks[i].slice(0,30)), 'adjacent windows overlap');
assert.equal(passageCandidates('x'.repeat(100000)).length,12);
const distinct=Array.from({length:5000},(_,i)=>String.fromCodePoint(0x4e00+i)).join('');
const all=passageCandidates(distinct);
assert(all.every(chunk=>distinct.includes(chunk)));
assert(all[0].includes(distinct.slice(0,500)));
assert(all.at(-1).endsWith(distinct.slice(-30)));

const paragraphs='a'.repeat(1450)+'\n'+'wholeword '.repeat(400);
const readable=passageCandidates(paragraphs);
assert(readable[1].startsWith('wholeword '), 'overlap starts at a preceding line boundary');
assert(readable.every(p=>paragraphs.includes(p)), 'readable boundaries preserve literal provenance');
console.log('Passage provenance, UTF-8, overlap and bounds passed.');

const sentenceSource='x'.repeat(1400)+'. '+('Complete sentence begins with é🙂 context and keeps the original wording. '.repeat(60));
const sentences=passageCandidates(sentenceSource);
assert(sentences[1].startsWith('Complete sentence begins'), 'window restores preceding sentence start within bounded lookback');
for(const passage of sentences) {
  assert(sentenceSource.includes(passage), 'sentence alignment stays a literal source substring');
  assert(!passage.includes('\ufffd'));
  assert(new TextEncoder().encode(passage).length<=1800);
}
for(let i=1;i<sentences.length;i++) assert(sentences[i-1].includes(sentences[i].slice(0,30)), 'sentence alignment never introduces a source gap');
assert(sentences.length<=12);
const distant='x'.repeat(1000)+'. '+Array.from({length:2000},(_,i)=>i.toString(36).padStart(4,'0')).join('');
const distantChunks=passageCandidates(distant);
assert(distant.indexOf(distantChunks[1])>=1200, 'sentence lookback remains bounded to 400 bytes');
console.log('Bounded sentence-start context preserves literal UTF-8 windows and overlap.');
