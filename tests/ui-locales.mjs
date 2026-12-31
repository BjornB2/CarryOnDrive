import assert from 'node:assert/strict';
import {readFileSync,readdirSync} from 'node:fs';
const json=path=>JSON.parse(readFileSync(path,'utf8'));
const names=json('internal/uilocale/languages.json');
const keys=json('tests/fixtures/ui-translation-keys.json');
const expected=Object.keys(names).filter(code=>!['nl','en'].includes(code)).sort();
assert.equal(Object.keys(names).length,27);
assert.equal(keys.length,1348);
assert.equal(new Set(keys).size,keys.length);
assert.deepEqual(readdirSync('web/locales').filter(n=>n.endsWith('.json')).map(n=>n.slice(0,-5)).sort(),expected);
const counts=s=>JSON.stringify([...s.matchAll(/\d+/g)].map(m=>m[0]).sort());
const structural=s=>JSON.stringify(s.match(/\{[^{}]+\}|%[sd]/g)||[]);
for(const code of expected){
 const words=json(`web/locales/${code}.json`);
 assert.deepEqual(Object.keys(words).sort(),[...keys].sort(),`${code}: complete canonical key set`);
 for(const key of keys){
  assert.equal(typeof words[key],'string',`${code}: ${key}`);
  assert(words[key].trim(),`${code}: empty ${key}`);
  assert.equal(counts(words[key]),counts(key),`${code}: changed numbers in ${key}`);
  assert.equal(structural(words[key]),structural(key),`${code}: changed placeholder in ${key}`);
  if(key.length>80)assert(words[key].length>=key.length*.4,`${code}: possibly truncated ${key}`);
 }
 for(const key of ['en-GB','en-US','eng','Library/Documents','Software/Local'])assert.equal(words[key],key,`${code}: technical identifier translated`);
}
console.log(`PASS ${expected.length} complete local dictionaries, ${keys.length} canonical UI texts each: no empty values, number or placeholder loss, truncated text or changed technical identifiers`);
