import assert from 'node:assert/strict';
import {browserSessionKey,browserSessionTTL,rememberedBrowserSession,rememberBrowserSession,forgetBrowserSession} from '../web/browser-session.ts';
const storage=()=>{const values=new Map();return {getItem:k=>values.get(k)??null,setItem:(k,v)=>values.set(k,String(v)),removeItem:k=>values.delete(k),clear:()=>values.clear()}};
globalThis.localStorage=storage();globalThis.sessionStorage=storage();
const now=1000;
assert.equal(rememberedBrowserSession(now),'');
rememberBrowserSession('fixture-session',now);
assert.equal(rememberedBrowserSession(now),'fixture-session');
sessionStorage.clear(); // A closed tab loses sessionStorage, unlike the bounded resume cache.
assert.equal(rememberedBrowserSession(now+100),'fixture-session');
assert.equal(rememberedBrowserSession(now+browserSessionTTL),'');
assert.equal(localStorage.getItem(browserSessionKey),null);
for(const bad of ['{','null',JSON.stringify({token:42,expires:2000}),JSON.stringify({token:'x'.repeat(257),expires:2000}),JSON.stringify({token:'x',expires:Infinity}),JSON.stringify({token:'x',expires:now+browserSessionTTL+1})]) {
 localStorage.setItem(browserSessionKey,bad);assert.equal(rememberedBrowserSession(now),'');
}
rememberBrowserSession('fixture-session',now);forgetBrowserSession();
assert.equal(sessionStorage.getItem('session'),null);assert.equal(localStorage.getItem(browserSessionKey),null);
// Disabled browser storage must not stop an already authorized page working.
Object.defineProperty(globalThis,'localStorage',{configurable:true,get(){throw Error('blocked')}});
Object.defineProperty(globalThis,'sessionStorage',{configurable:true,get(){throw Error('blocked')}});
assert.doesNotThrow(()=>rememberBrowserSession('fixture-session',now));assert.doesNotThrow(()=>forgetBrowserSession());assert.equal(rememberedBrowserSession(now),'');
console.log('PASS browser resume cache: closed-tab recovery, bounded expiry, malformed data, cleanup and blocked storage');
