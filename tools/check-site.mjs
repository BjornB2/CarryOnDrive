// Static publication checks. No browser, network or personal workbench required.
import assert from 'node:assert/strict';
import {readFileSync, readdirSync, lstatSync, existsSync} from 'node:fs';
import {createHash} from 'node:crypto';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const site = path.join(root, 'site');
const read = p => readFileSync(path.join(site, p), 'utf8');
const json = p => JSON.parse(read(p));
const languages = json('locales/languages.json');
const codes = Object.keys(languages).sort();
assert.equal(codes.length, 27);
const appLanguages = path.join(root, 'internal/uilocale/languages.json');
if (existsSync(appLanguages)) {
  assert.deepEqual(codes, Object.keys(JSON.parse(readFileSync(appLanguages, 'utf8'))).sort());
}
const english = json('locales/en.json');
const keys = Object.keys(english).sort();
const placeholders = s => [...s.matchAll(/\{[a-zA-Z][a-zA-Z0-9_]*\}/g)].map(m => m[0]).sort();
for (const code of codes) {
  const dict = json(`locales/${code}.json`);
  assert.deepEqual(Object.keys(dict).sort(), keys, `Translation keys: ${code}`);
  for (const key of keys) {
    assert.equal(typeof dict[key], 'string', `${code}:${key}`);
    assert(dict[key].trim(), `Empty translation: ${code}:${key}`);
    assert.deepEqual(placeholders(dict[key]), placeholders(english[key]), `${code}:${key}`);
  }
}
// The classic-script translation bundle must match the editable dictionaries.
const bundle = read('translations.js');
const match = bundle.match(/window\.COD_SITE_TRANSLATIONS\s*=\s*([\s\S]*);\s*$/);
assert(match, 'Expected a static local translation bundle');
const bundled = JSON.parse(match[1]);
for (const code of codes) assert.deepEqual(bundled[code], json(`locales/${code}.json`));

const manifest = json('assets/screenshots/manifest.json');
assert.equal(manifest.device, 'desktop');
assert(manifest.images.length >= 11);
for (const item of manifest.images) {
  assert.equal(path.basename(item.file), item.file);
  const bytes = readFileSync(path.join(site, 'assets/screenshots', item.file));
  assert.equal(bytes.subarray(0, 8).toString('hex'), '89504e470d0a1a0a');
  assert.equal(bytes.readUInt32BE(16), 1600, item.file);
  assert.equal(bytes.readUInt32BE(20), 1100, item.file);
  assert.equal(createHash('sha256').update(bytes).digest('hex'), item.sha256, item.file);
}
const html = read('index.html');
for (const m of html.matchAll(/<(?:script|img|link)\b[^>]*?\b(?:src|href)=["']([^"']+)["']/g)) {
  const url = m[1];
  assert(!/^(?:https?:|\/\/|\/)/i.test(url), `External or root-absolute asset: ${url}`);
  const relative = url.split(/[?#]/)[0];
  assert(!relative.split('/').includes('..'));
  assert(existsSync(path.join(site, relative)), `Missing asset: ${relative}`);
}
function walk(dir) {
  for (const name of readdirSync(dir)) {
    const p = path.join(dir, name), stat = lstatSync(p);
    assert(!stat.isSymbolicLink(), 'No symlinks in website');
    if (stat.isDirectory()) walk(p);
    else {
      assert(!/\.(?:gguf|safetensors|zim|sqlite|pem|p12|pfx)$/i.test(name), `Unexpected material: ${name}`);
      assert(!/^\.(?:env|git)/.test(name), `Unexpected private file: ${name}`);
    }
  }
}
walk(site);
console.log(`PASS static site: ${codes.length} languages, ${keys.length} keys, ${manifest.images.length} genuine desktop screenshots, local assets and safe project-relative paths.`);
