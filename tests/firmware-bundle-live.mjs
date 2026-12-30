import assert from 'node:assert/strict';
import {writeFileSync} from 'node:fs';
import {join} from 'node:path';
import {launchBrowser} from './browser.mjs';
const url=process.env.COD_TEST_URL,evidence=process.env.COD_BUNDLE_EVIDENCE,expected=Number(process.env.COD_BUNDLE_EXPECTED_FILES||56);
if(!url||!evidence)throw Error('Requires an isolated prepared launcher session');
const browser=await launchBrowser(),errors=[],batches=[];
try{
 const page=await browser.newPage({viewport:{width:1440,height:1100}});page.setDefaultTimeout(20000);
 page.on('pageerror',error=>errors.push(String(error.message).replaceAll(url,'<isolated-session>')));
 await page.route('**/api/wiki/batch',async route=>{batches.push(route.request().postDataJSON());await route.fulfill({contentType:'application/json',body:'true'})});
 await page.goto(url);await page.getByRole('button',{name:'Content beheren',exact:true}).click();await page.getByTestId('tool-updates').click();
 const group=page.locator('.edition-updates .wada-update-package');await group.waitFor();assert.equal(await group.count(),1,'firmware update was split into per-device cards');
 assert.equal(await page.locator('.edition-updates .edition-row:visible').count(),1,'individual device updates remain visible');
 assert.match(await group.innerText(),new RegExp('\\b'+expected+' bestanden\\b'));
 assert.equal(await group.locator('details').getAttribute('open'),null,'device details dominate the package card');
 const state=await page.evaluate(async()=>{const r=await fetch('/api/wiki/state',{method:'POST',headers:{'X-Session':sessionStorage.getItem('session')}});if(!r.ok)throw Error('fixture state unavailable');return r.json()});
 const ids=state.Updates.filter(u=>u.New.SourceURL?.startsWith('https://github.com/ALLFATHER-BV/wadamesh/releases/download/')).map(u=>u.New.ID);assert.equal(ids.length,expected);assert.equal(state.Queue?.length||0,0);
 const button=group.getByRole('button',{name:'Pakket bijwerken',exact:true});assert.equal(await button.isEnabled(),true);
 await group.screenshot({path:join(evidence,'actual-package-desktop.png')});
 await button.click();await page.waitForFunction(()=>!document.querySelector('.wada-update-package button')?.disabled);assert.equal(batches.length,1);assert.deepEqual([...batches[0]].sort(),[...ids].sort(),'one package click did not submit every current firmware member exactly once');assert.equal(new Set(batches[0]).size,expected);assert.deepEqual(errors,[]);
 const report={result:'PASS',exactLauncher:true,actualBrowser:true,desktopWidth:1440,installedFirmwareMembers:expected,visiblePackageCards:1,packageActions:1,submittedUniqueIDs:expected,actualPackageDownloadIntercepted:true,firmwareExecutedOrFlashed:false,userDataModified:false};writeFileSync(join(evidence,'exact-package-browser.json'),JSON.stringify(report,null,2)+'\n');console.log('PASS actual desktop browser: one WadaMesh package update for '+expected+' existing firmware members; one captured normal batch action; no content download or flashing');
}catch(error){throw new Error(String(error.message).replaceAll(url,'<isolated-session>'))}finally{await browser.close()}
