import { launchBrowser, screenshotPath } from "./browser.mjs";
import {createServer} from 'vite';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const base=process.cwd();
const current=JSON.parse(readFileSync(`${base}/internal/library/mapdata/stable-catalog.json`));
const retired=['catalog','europe','extract-catalog'].flatMap(n=>JSON.parse(readFileSync(`${base}/internal/library/mapdata/${n}.json`))).map(p=>({...p,LegacyMap:true,ManualOnly:true}));
const packages=[...current,...retired.filter(p=>p.Country?.startsWith('FRA-')&&p.Purpose==='standard').slice(0,1)];
const guides=JSON.parse(readFileSync(`${base}/internal/library/guides.json`));
const book=p=>({ID:p.ID+'@'+p.Version,Name:p.ID,Title:p.NL,Country:p.Country,Category:p.Category||'emergency-plans',ManualOnly:p.ManualOnly,LegacyMap:p.LegacyMap,Purpose:p.Purpose||'',Format:p.Kind==='map'?'PMTILES':'PDF',Publisher:p.Publisher,Language:p.Language,Flavour:'',File:'',Size:p.Size,Date:p.Version,Profiles:p.Profiles||''});
const books=[...packages,...guides].map(book);
const french=books.filter(b=>b.Country==='FRA'&&!b.LegacyMap);
assert.equal(french.length,3);const frStandard=french.find(b=>b.Purpose==='standard');
const frLegacy=books.find(b=>b.LegacyMap&&b.Country?.startsWith('FRA-')&&b.Purpose==='standard');assert(frLegacy);
const spain=books.find(b=>b.Country==='ESP'&&!b.LegacyMap&&b.Purpose==='standard');
const world=books.find(b=>b.Name==='map-world6');assert.equal(world.Size,current.find(p=>p.ID==='map-world6').Size);
const nl=books.filter(b=>b.Country==='NLD');
const harness=`/** @jsxImportSource preact */
import {h,render} from 'preact';import {useState} from 'preact/hooks';import {MapPicker} from '/maps.tsx';import {CountrySources} from '/country-sources.tsx';import {groupsFor} from '/composition.ts';import {setUILocale} from '/i18n.ts';import '/style.css';import '/wiki.css';
const books=${JSON.stringify(books)};setUILocale('nl');
const prefs={Language:'nl',Countries:['FR'],Preferred:['fra','eng']};
const coverage={FR:books.filter(b=>b.Country?.startsWith('FRA')).map(b=>b.Name),NL:books.filter(b=>b.Country==='NLD').map(b=>b.Name)};
window.profileCounts={};for(const level of ['compact','standard','extended']){for(const country of ['FR','NL']){const result=groupsFor(books,{prefs:{...prefs,Countries:[country]},regions:{}},{Coverage:coverage},['fra','eng'],level);window.profileCounts[country+level]=result.filter(g=>g.books[0].Format==='PMTILES'&&g.profiles.includes('Voyager')).map(g=>g.books[0].Name)}}
function Demo(){const [selected,select]=useState([]);return <><MapPicker books={books} installed={new Set([${JSON.stringify(nl[0].ID)},${JSON.stringify(frLegacy.ID)}])} queued={new Set()} pending={[{ID:${JSON.stringify(frStandard.ID)},Received:1000000}]} budget={1e12} disabled={false} locale='nl' removeButton={()=>null} submit={ids=>window.submitted=ids}/><CountrySources locale='nl' countries={['FR']} books={books} selected={selected} disabled={false} select={b=>select(old=>[...old,b.ID])}/></>};render(<Demo/>,document.getElementById('root'));`;
const server=await createServer({configFile:false,root:base+'/web',plugins:[{name:'europe-test',resolveId(id){if(id==='/eu-harness.tsx')return id},load(id){if(id==='/eu-harness.tsx')return harness}}],server:{host:'127.0.0.1',port:0,watch:null,hmr:false},logLevel:'error'});
await server.listen();const origin=server.resolvedUrls.local[0];const browser=await launchBrowser();
try{
 const p=await browser.newPage();p.setDefaultTimeout(5000);const errors=[];const outside=[];p.on('pageerror',e=>errors.push(e.message));
 await p.route('**/*',r=>{if(!r.request().url().startsWith(origin)){outside.push(r.request().url());return r.abort()}if(new URL(r.request().url()).pathname==='/eu-test')return r.fulfill({contentType:'text/html',body:'<div id="root"></div><script type="module" src="/eu-harness.tsx"></script>'});return r.continue()});
 await p.goto(origin+'eu-test');await p.locator('[data-map]').first().waitFor();
 const france=p.locator('path[data-country="FRA"]');assert.equal(await france.getAttribute('role'),'button');assert.match(await france.getAttribute('class'),/installed-partial/);
 const countryRows=p.locator('.map-region').filter({hasNot:p.locator('[data-map^="map-border"]')});assert.equal(await countryRows.count(),42);assert.equal(await countryRows.locator('.map-edition-choice').count(),126,'exactly three visible choices per country, excluding the existing border region');
 assert.equal(await p.locator('.map-legacy-regions').count(),1,'installed old French region remains available separately');
 for(const legacy of books.filter(b=>b.LegacyMap))assert.equal(await p.locator(`[data-map="${legacy.Name}"]`).count(),0,'legacy offers must not be re-offered');
 const worldButton=p.locator('[data-map="map-world6"]');assert.equal(await worldButton.getAttribute('aria-pressed'),'false');assert((await worldButton.innerText()).includes(new Intl.NumberFormat('nl',{maximumFractionDigits:2}).format(world.Size/1e6)+' MB'));assert.match(await worldButton.innerText(),/Zoom 6/);
 const worldRect=await worldButton.boundingBox(),searchRect=await p.getByRole('searchbox',{name:'Kaartgebied'}).boundingBox();assert(worldRect.y<searchRect.y,'world option must remain above search');
 assert(await p.getByRole('button',{name:'Downloaden (0)',exact:true}).isDisabled(),'world must not be automatically selected');
 await worldButton.click();await p.getByRole('button',{name:'Downloaden (1)',exact:true}).waitFor();assert((await p.locator('.map-submit').innerText()).includes(new Intl.NumberFormat('nl',{maximumFractionDigits:2}).format(world.Size/1e6)+' MB'));
 await france.focus();await p.keyboard.press('Enter');await p.waitForFunction(name=>document.querySelector(`button[data-map="${name}"]`)?.getAttribute('aria-pressed')==='true',frStandard.Name);
 for(const b of french)assert.equal(await p.locator(`[data-map="${b.Name}"]`).getAttribute('aria-pressed'),String(b.ID===frStandard.ID));
 const total=frStandard.Size+world.Size-1e6;
 const expected=(total>=1e9?total/1e9:total/1e6).toLocaleString('nl',{maximumFractionDigits:2})+(total>=1e9?' GB':' MB');assert((await p.locator('.map-submit').innerText()).includes(expected),'exact remaining French bytes plus world');
 await p.getByRole('button',{name:'Downloaden (2)',exact:true}).click();assert.deepEqual((await p.evaluate(()=>window.submitted)).sort(),[frStandard.ID,world.ID].sort());
 await worldButton.click();
 for(const purpose of ['compact','full','standard']){const b=french.find(b=>b.Purpose===purpose);if(purpose!=='standard'||await p.locator(`[data-map="${b.Name}"]`).getAttribute('aria-pressed')!=='true')await p.locator(`[data-map="${b.Name}"]`).click();await p.getByRole('button',{name:'Downloaden (1)',exact:true}).waitFor();assert.equal(await p.locator('.map-region button[aria-pressed="true"]:not(:disabled)').count(),1,'switching detail replaces only the French choice')}
 await p.locator(`[data-map="${spain.Name}"]`).click();await p.getByRole('searchbox',{name:'Kaartgebied'}).fill('Finland');assert.equal(await p.locator('.map-region').count(),1);await p.getByRole('button',{name:'Downloaden (2)',exact:true}).waitFor();assert(await worldButton.isVisible(),'world option disappears with country search');
 await worldButton.click();await p.getByRole('button',{name:'Downloaden (3)',exact:true}).waitFor();await p.getByRole('searchbox',{name:'Kaartgebied'}).fill('');assert.equal(await p.locator(`[data-map="${frStandard.Name}"]`).getAttribute('aria-pressed'),'true');assert.equal(await p.locator(`[data-map="${spain.Name}"]`).getAttribute('aria-pressed'),'true');
 await france.focus();await p.keyboard.press(' ');await p.getByRole('button',{name:'Downloaden (2)',exact:true}).click();assert.deepEqual((await p.evaluate(()=>window.submitted)).sort(),[spain.ID,world.ID].sort());
 const profiles=await p.evaluate(()=>window.profileCounts);for(const level of ['compact','standard','extended']){assert.equal(profiles['FR'+level].length,1);assert.equal(profiles['NL'+level].length,1);assert.deepEqual(profiles['FR'+level],[french.find(b=>b.Purpose===(level==='extended'?'full':level)).Name])}assert.deepEqual(profiles.NLcompact,['map-nld12']);assert.deepEqual(profiles.NLstandard,['map-nld14']);assert.deepEqual(profiles.NLextended,['map-nld15']);
 const sources=p.locator('.country-sources');await sources.locator('summary').click();assert.equal(await sources.locator('[data-country-source]').count(),1);assert.equal(await sources.locator('[data-country-source="FR"] button').count(),1);await sources.getByRole('button',{name:'Selecteren',exact:true}).click();assert(await sources.getByRole('button',{name:'Geselecteerd',exact:true}).isDisabled());
 await sources.getByLabel('Land',{exact:true}).selectOption('');assert.equal(await sources.locator('[data-country-source]').count(),27);assert.equal(await sources.locator('select option').count(),28);assert.equal(await sources.locator('[data-country-source="MT"] button').count(),0);assert.match(await sources.locator('[data-country-source="MT"]').innerText(),/nog geen gecontroleerd offline document/);
 for(const width of [1280,390]){await p.setViewportSize({width,height:1000});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));await p.evaluate(()=>scrollTo(0,0));await p.screenshot({path:screenshotPath('cod-europe-map-'+width+'.png'),fullPage:false});await sources.getByRole('combobox').selectOption('FR');await sources.scrollIntoViewIfNeeded();await p.screenshot({path:screenshotPath('cod-europe-sources-'+width+'.png'),fullPage:false});await sources.getByRole('combobox').selectOption('')}
 assert.deepEqual(errors,[]);assert.deepEqual(outside,[]);
 console.log('PASS EU catalogue: 42 country triplets, one whole-France choice by keyboard, legacy region retained separately, world opt-in/current size, totals/partial bytes, filter persistence, one correct detail per profile, 27 official country sources, verified downloads only, no external requests, 390/1280px');
}finally{await browser.close();await server.close()}
