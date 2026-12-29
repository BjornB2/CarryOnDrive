import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {gunzipSync} from 'node:zlib';
import {createHash} from 'node:crypto';
import {groupsFor} from '../web/composition.ts';
const json=p=>JSON.parse(readFileSync(p,'utf8'));
const legacy=json('internal/library/mapdata/europe.json');
const base=json('internal/library/mapdata/catalog.json');
const extracts=json('internal/library/mapdata/extract-catalog.json');
const proof=json('tests/fixtures/europe-variant-validation.json');
assert.equal(legacy.length,82);assert.equal(proof.length,35);assert(legacy.every(p=>p.LegacyMap&&p.ManualOnly),'legacy offers must be preserved but manual');
assert.equal(extracts.length,117);assert.equal(new Set(extracts.map(p=>p.Country)).size,39);
const stable=json('internal/library/mapdata/stable-catalog.json');assert.equal(stable.length,127);
const canonical=stable.filter(p=>p.Country!=='REG'&&p.Country!=='WLD'&&p.Purpose!=='world');
assert.equal(canonical.length,126);const countries=[...new Set(canonical.map(p=>p.Country))];assert.equal(countries.length,42);
const old=[...base,...legacy,...extracts].map(p=>({...p,LegacyMap:true,ManualOnly:true}));
const all=[...stable,...old];assert.equal(new Set(stable.map(p=>p.ID)).size,stable.length,'current package IDs must remain unique');
const sha=b=>createHash('sha256').update(b).digest('hex');
const pins=new Set();const plans=new Map();
for(const p of extracts){
 assert.equal(p.Digest,'');assert.match(p.ExtractID,/^[a-f0-9]{64}$/);assert(!p.LegacyMap&&!p.ManualOnly);
 const raw=gunzipSync(readFileSync(`internal/library/mapdata/extracts/${p.ExtractID}.json.gz`));assert.equal(sha(raw),p.ExtractID,'plan identity mismatch');
 const plan=JSON.parse(raw);plans.set(p.ID,plan);pins.add(plan.SourceHeaderSHA256);
 assert.equal(plan.Schema,1);assert.equal(plan.SourceURL,'https://build.protomaps.com/20261222.pmtiles');assert.equal(p.URL,plan.SourceURL);assert.equal(plan.SourceETag,'"3759c5661649c0bdda7c12d267f607df-524"');assert.equal(plan.SourceSize,140521408980);assert.match(plan.SourceHeaderSHA256,/^[a-f0-9]{64}$/);
 assert.equal(plan.Country,p.Country);assert.equal(plan.MaxZoom,{compact:12,standard:14,full:15}[p.Purpose]);assert.equal(plan.OutputSize,p.Size);
 const head=Buffer.from(plan.Head,'base64');assert.equal(head.subarray(0,7).toString(),'PMTiles');assert.equal(head[7],3);assert.equal(head[101],plan.MaxZoom);assert.equal(Number(head.readBigUInt64LE(56)),head.length);assert.equal(Number(head.readBigUInt64LE(64))+head.length,p.Size);
 let size=head.length;for(const [start,length] of plan.Ranges){assert(Number.isSafeInteger(start)&&Number.isSafeInteger(length)&&start>=16384&&length>0&&start+length<=140166545322);size+=length}assert.equal(size,p.Size,'exact output/download size');
 assert.notEqual(p.ExtractID,sha(head),'prefix checksum must not masquerade as plan identity');
}
assert.equal(pins.size,1,'all plans must share the exact source header pin');
for(const country of countries){
 const own=canonical.filter(p=>p.Country===country);assert.deepEqual(own.map(p=>p.Purpose).sort(),['compact','full','standard']);
 const by=Object.fromEntries(own.map(p=>[p.Purpose,p]));assert(by.compact.Size<=by.standard.Size&&by.standard.Size<=by.full.Size,country+' non-monotonic sizes');
 assert(own.every(p=>!p.LegacyMap&&!p.ManualOnly),country+' current tiers must be offered');
}
// All previously verified public archives keep their exact IDs and payload hashes.
for(const checked of proof){const p=legacy.find(p=>p.ID===checked.ID);assert(p);assert.equal(p.Purpose,'full');for(const key of ['Country','URL','Size','Digest'])assert.equal(p[key],checked[key],p.ID+': '+key);assert.equal(checked.MaxZoom,15);assert.equal(checked.SampleZoom,15);assert.match(p.Digest,/^[a-f0-9]{64}$/)}
assert(!all.some(p=>p.URL.endsWith('/spain_north_east_20260320.pmtiles')),'known corrupt archive offered');
assert(legacy.some(p=>p.ID==='map-eu-france-southeast14'&&p.Purpose==='standard'),'existing Corsica choice removed');
const book=p=>({ID:p.ID,Name:p.ID,Title:p.EN,Country:p.Country,Format:'PMTILES',Category:'maps',Purpose:p.Purpose,ManualOnly:p.ManualOnly,LegacyMap:p.LegacyMap,Language:'mul',Flavour:'',File:'',Size:p.Size,Date:p.Version});
const books=all.map(book),levels=['compact','standard','extended'];
const expectedPurpose=level=>level==='extended'?'full':level;
function selected(country,level,installed=[]){const visible=books.filter(b=>!b.LegacyMap||installed.includes(b.Name));const own=visible.filter(b=>b.Country===country||b.Country?.startsWith(country+'-'));const meta={Coverage:{[country]:own.map(b=>b.Name)},Series:Object.fromEntries(installed.map(Name=>[Name,{Name,Installed:true}]))};return groupsFor(visible,{prefs:{Countries:[country],Preferred:['eng']},regions:{}},meta,['eng'],level).filter(g=>g.books[0].Format==='PMTILES'&&g.profiles.includes('Voyager')).map(g=>g.books[0])}
for(const country of countries)for(const level of levels){const chosen=selected(country,level);assert.equal(chosen.length,1,country+level);assert.equal(chosen[0].ID,canonical.find(p=>p.Country===country&&p.Purpose===expectedPurpose(level)).ID,country+level+' wrong tier')}
for(const old of legacy){
 const country=old.Country.split('-')[0];if(!countries.includes(country))continue;
 for(const level of levels){const chosen=selected(country,level,[old.ID]);assert.equal(chosen.length,1,old.ID+level+' duplicate map');const expected=!old.Country.includes('-')&&old.Purpose===expectedPurpose(level)?old.ID:canonical.find(p=>p.Country===country&&p.Purpose===expectedPurpose(level)).ID;assert.equal(chosen[0].ID,expected,old.ID+level+' installed/manual policy')}
}
console.log('PASS 39 canonical country triplets + NL/BE/DE = 126 real choices; exact plan identities/pins/prefixes/ranges/sizes and same regions; all levels select correctly; 82 legacy archives preserved, only installed whole-country same-level reuse; regional/manual archives never automatic');
