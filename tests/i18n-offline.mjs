import { launchBrowser } from "./browser.mjs";
import {createServer} from 'vite';
import assert from 'node:assert/strict';
const base=process.cwd();
const fixtures={fr:{'Save':'Enregistrer','Download':'Télécharger','Remove':'Supprimer','Without images':'Sans images','Choose sources':'Choisir des sources'},nb:{'Save':'Lagre'},mt:{'Save':7}};
const fakeLoaders=Object.keys(fixtures).map(code=>`${JSON.stringify(`./locales/${code}.json`)}:()=>import(${JSON.stringify(`/__i18n-fixture/${code}.js`)})`).join(',');
const server=await createServer({configFile:false,root:base+'/web',plugins:[{
 name:'i18n-fixture',enforce:'pre',
 resolveId(id){if(id.startsWith('/__i18n-fixture/'))return '\0'+id;if(id==='/i18n-harness.js')return id},
 load(id){if(id==='/i18n-harness.js')return `import * as api from '/i18n.ts'; window.i18n=api;`;if(id.startsWith('\0/__i18n-fixture/'))return 'export default '+JSON.stringify(fixtures[id.split('/').at(-1).slice(0,-3)])},
 transform(code,id){if(id.replaceAll('\\','/')===base.replaceAll('\\','/')+'/web/i18n.ts')return code.replace(/const loaders = [^;]+;/,`const loaders:Record<string,()=>Promise<{default:Dictionary}>> = {${fakeLoaders}};`)}
}],server:{host:'127.0.0.1',port:0,watch:null,hmr:false},logLevel:'error'});
await server.listen();const origin=server.resolvedUrls.local[0];const browser=await launchBrowser();
try{
 const p=await browser.newPage();p.setDefaultTimeout(5000);const errors=[],outside=[],dictionaryRequests=[];p.on('pageerror',e=>errors.push(e.message));
 await p.route('**/*',r=>{if(!r.request().url().startsWith(origin)){outside.push(r.request().url());return r.abort()}const path=new URL(r.request().url()).pathname;if(path==='/i18n-test')return r.fulfill({contentType:'text/html',body:'<script type="module" src="/i18n-harness.js"></script>'});if(path.includes('i18n-fixture'))dictionaryRequests.push(path);return r.continue()});
 await p.goto(origin+'i18n-test');await p.waitForFunction(()=>!!window.i18n);
 const initial=await p.evaluate(()=>{const a=window.i18n;return {keys:Object.keys(a.languages),normalize:[a.normalizeLocale('fr-FR'),a.normalizeLocale('no_NO'),a.normalizeLocale('xx-XX'),a.normalizeLocale('de-DE')],before:a.translatePair('fr','Downloaden','Download')}});
 assert.deepEqual(initial.keys.sort(),['nl','en','fr','nb','mt'].sort());assert.deepEqual(initial.normalize,['fr','nb','en','en']);assert.equal(initial.before,'Download');assert.deepEqual(dictionaryRequests,[]);
 const loaded=await p.evaluate(async()=>{const a=window.i18n;await Promise.all([a.loadLocale('fr'),a.loadLocale('fr')]);a.setUILocale('fr');return {pair:a.translatePair('fr','Downloaden','Download'),bool:a.translatePair(false,'Verwijderen','Remove'),trueNL:a.translatePair(true,'Verwijderen','Remove'),text:a.uiText(' Opslaan\n'),unknown:a.uiText(' Unknown label '),dict:a.translate('fr',{'Bewaren':'Save'},'Bewaren'),edition:a.editionLabel('fr','nopic'),space:a.translatePair('fr',' van ',' Save '),format:a.formatLocale(false),prototype:a.uiText('constructor')}});
 assert.deepEqual(loaded,{pair:'Télécharger',bool:'Supprimer',trueNL:'Verwijderen',text:' Enregistrer\n',unknown:' Unknown label ',dict:'Enregistrer',edition:'Sans images',space:' Enregistrer ',format:'fr',prototype:'constructor'});
 const frRequests=dictionaryRequests.length;await p.evaluate(async()=>{await window.i18n.loadLocale('fr');await window.i18n.loadLocale('nl');await window.i18n.loadLocale('en')});assert.equal(dictionaryRequests.length,frRequests);
 const fallback=await p.evaluate(async()=>{const a=window.i18n;await a.loadLocale('nb');a.setUILocale('nb');const nb=a.uiText('Opslaan');a.setUILocale('en');const en=a.uiText('  Opslaan\n');a.setUILocale('nl');return {nb,en,nl:a.uiText('  Opslaan\n'),formatNL:a.formatLocale(true),formatFalseNL:a.formatLocale(false),unknown:a.translatePair('xx','Bewaren','Save'),bare:a.translate('en',{},'Stel je noodpakket samen ↗')}});
 assert.deepEqual(fallback,{nb:'Lagre',en:'  Save\n',nl:'  Opslaan\n',formatNL:'nl',formatFalseNL:'en',unknown:'Save',bare:'Prepare your emergency kit ↗'});
 assert(await p.evaluate(async()=>{try{await window.i18n.loadLocale('mt');return false}catch{return true}}));
 assert.deepEqual(errors,[]);assert.deepEqual(outside,[]);
 console.log('PASS real i18n helpers: available languages only, local lazy loading/cache, NL/EN and unknown fallback, regional/no normalization, whitespace, boolean helpers, number locale, bare Dutch aliases, malformed dictionary rejected, no external requests');
}finally{await browser.close();await server.close()}
