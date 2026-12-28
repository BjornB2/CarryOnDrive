#!/usr/bin/env python3
"""Opt-in native ZIM ABI smoke using only reviewed local runtime ZIPs.

Example (macOS Apple Silicon; no downloads or user-library access):
  COD_ZIM_RUNTIME_SMOKE=1 python3 tools/ai-index/zim-runtime-smoke.py \
    --packages-dir /path/to/local/runtime-assets --report /new/report.json

Only the two macOS package trees execute. The other three ZIPs are never
executed. All inputs are read-only; generated runtime trees and the original
synthetic ZIM are temporary unless --fixture-out explicitly retains that ZIM.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import platform
import re
import shutil
import stat
import subprocess
import tempfile
import time
import zipfile

EXECUTABLES = {
    'node', 'node.exe', 'ollama', 'ollama.exe', 'sqlite-rag', 'sqlite-rag.exe',
    'llama-server', 'llama-server.exe', 'llama-quantize', 'llama-quantize.exe',
}
NOTICE = 'COD-DISTRIBUTION-NOTICES.txt'
PROBE = r'''import assert from 'node:assert/strict';
import {pathToFileURL} from 'node:url';
const [entry, fixture, mode] = process.argv.slice(2);
const z = await import(pathToFileURL(entry).href);
const html = '<h1>Original synthetic fixture</h1><p>CarryOnDrive ZIM runtime ABI smoke 2026.</p>';
const article = 'fixture/article';
if (mode === 'create') {
  const creator = new z.Creator().configIndexing(false, 'en').configNbWorkers(1).startZimCreation(fixture);
  await creator.addItem(new z.StringItem(article, 'text/html', 'Original synthetic fixture', {FRONT_ARTICLE:1, COMPRESS:1}, html));
  creator.addMetadata('Title', 'CarryOnDrive original synthetic ZIM fixture');
  creator.addMetadata('Language', 'eng');
  creator.addMetadata('Description', 'Original generated test article; no downloaded collection.');
  creator.setMainPath(article);
  await creator.finishZimCreation();
}
const archive = new z.Archive(fixture);
const e = await archive.getEntryByPath(article);
assert.equal(e.path, article);
assert.equal(e.title, 'Original synthetic fixture');
const item = typeof e.getItem === 'function' ? await e.getItem(true) : await e.item;
const data = item.data instanceof Uint8Array ? item.data : item.data.data;
assert.equal(new TextDecoder().decode(data), html);
let count=0;
for (const entry of archive.iterByPath()) { if(entry.path===article) count++; }
assert.equal(count,1);
console.log(JSON.stringify({result:'PASS', architecture:process.arch, created:mode==='create', articleRead:true, iteratedArticle:true}));
'''


def digest(path: Path) -> str:
    h = hashlib.sha256()
    with path.open('rb') as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b''):
            h.update(chunk)
    return h.hexdigest()


def valid_name(value: str) -> bool:
    p = PurePosixPath(value)
    return bool(value) and not p.is_absolute() and '\\' not in value and ':' not in value and '\0' not in value and all(x not in ('', '.', '..') for x in value.split('/'))


def unpack(zip_path: Path, descriptor: dict, pins: dict, destination: Path) -> dict:
    if zip_path.is_symlink() or not zip_path.is_file():
        raise ValueError('runtime-zip-missing-or-symlink')
    if zip_path.stat().st_size != descriptor['Size'] or digest(zip_path) != descriptor['SHA256']:
        raise ValueError('runtime-zip-size-or-hash')
    if pins.get(descriptor['Target']) != descriptor['ManifestSHA256']:
        raise ValueError('runtime-compiled-pin')
    with zipfile.ZipFile(zip_path) as z:
        infos = z.infolist()
        names = [i.filename for i in infos]
        if len(infos) != descriptor['FileCount'] or len(set(n.casefold() for n in names)) != len(infos):
            raise ValueError('runtime-entry-count-or-alias')
        if 'runtime-manifest.json' not in names:
            raise ValueError('runtime-manifest-missing')
        if z.getinfo('runtime-manifest.json').file_size > 2 << 20:
            raise ValueError('runtime-manifest-expanded-size')
        manifest_bytes = z.read('runtime-manifest.json')
        if len(manifest_bytes) > 2 << 20 or hashlib.sha256(manifest_bytes).hexdigest() != descriptor['ManifestSHA256']:
            raise ValueError('runtime-manifest-hash')
        manifest = json.loads(manifest_bytes)
        if manifest['Version'] != 1:
            raise ValueError('runtime-manifest-version')
        allowed = {x['Path']: x for x in manifest['Files']}
        if len(allowed) != len(manifest['Files']):
            raise ValueError('runtime-manifest-duplicate')
        allowed['runtime-manifest.json'] = {'Size':len(manifest_bytes), 'SHA256':descriptor['ManifestSHA256']}
        allowed[NOTICE] = {'Size':descriptor['NoticeSize'], 'SHA256':descriptor['NoticeSHA256']}
        if set(allowed) != set(names) or sum(x['Size'] for x in allowed.values()) != descriptor['UnpackedSize']:
            raise ValueError('runtime-allowlist-or-expanded-size')
        for item in infos:
            mode = item.external_attr >> 16
            perms = stat.S_IMODE(mode)
            if not valid_name(item.filename) or not stat.S_ISREG(mode) or item.is_dir() or item.file_size != allowed[item.filename]['Size']:
                raise ValueError('runtime-nonregular-or-invalid-path')
            if perms not in (0o644, 0o755) or perms == 0o755 and PurePosixPath(item.filename).name not in EXECUTABLES:
                raise ValueError('runtime-mode')
        destination.mkdir()
        for item in infos:
            target = destination.joinpath(*PurePosixPath(item.filename).parts)
            target.parent.mkdir(parents=True, exist_ok=True)
            h = hashlib.sha256()
            with z.open(item) as source, target.open('xb') as out:
                for chunk in iter(lambda: source.read(1024 * 1024), b''):
                    h.update(chunk)
                    out.write(chunk)
                out.flush()
                os.fsync(out.fileno())
            if h.hexdigest() != allowed[item.filename]['SHA256']:
                raise ValueError('runtime-payload-hash')
            target.chmod(stat.S_IMODE(item.external_attr >> 16))
    return {'zipSHA256':descriptor['SHA256'], 'manifestSHA256':descriptor['ManifestSHA256'], 'verifiedFiles':len(allowed), 'hashes':'PASS', 'modes':'PASS'}


def sanitized_env(temp: Path) -> dict:
    env = {k:v for k,v in os.environ.items() if not k.startswith(('LD_', 'DYLD_', 'OLLAMA_')) and k not in ('NODE_OPTIONS', 'NODE_PATH', 'NAPI_RS_NATIVE_LIBRARY_PATH')}
    for key in ('HOME','USERPROFILE','LOCALAPPDATA','APPDATA','TMPDIR','TMP','TEMP','XDG_CONFIG_HOME','XDG_CACHE_HOME'):
        env[key] = str(temp)
    return env


def probe(runtime: Path, fixture: Path, script: Path, *, mode: str, translated: bool, temp: Path) -> dict:
    package = '@leonsilicon/napi-libzim' if translated else '@openzim/libzim'
    command = ['/usr/bin/arch', '-x86_64' if translated else '-arm64', str(runtime/'node/bin/node'), str(script), str(runtime/'node_modules'/package/'dist/index.js'), str(fixture), mode]
    started = time.monotonic()
    process = subprocess.run(command, cwd=runtime, env=sanitized_env(temp), capture_output=True, text=True, timeout=90)
    if process.returncode:
        message = process.stderr.lower()
        category = 'native-addon-load' if any(x in message for x in ('dlopen','image not found','library not loaded','cannot find module')) else 'zim-binding-operation'
        # Bounded synthetic-only diagnostic, with the temporary fixture path
        # removed. It contains no user-library source or provider output.
        diagnostic = process.stderr.replace(str(temp), '<temporary-fixture>')[-3000:]
        diagnostic = re.sub(r'/Users/[^/\s]+', '/Users/<redacted>', diagnostic)
        raise RuntimeError(json.dumps({'category':category,'exitCode':process.returncode,'diagnostic':diagnostic}))
    outputs = [line for line in process.stdout.splitlines() if line.startswith('{')]
    result = json.loads(outputs[-1])
    if result.get('result') != 'PASS' or result.get('architecture') != ('x64' if translated else 'arm64'):
        raise ValueError('unexpected-binding-result')
    return {**result, 'binding':package, 'execution':'Rosetta x86_64; not physical Intel hardware' if translated else 'native Apple Silicon', 'seconds':round(time.monotonic()-started,3)}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--packages-dir', required=True, type=Path)
    parser.add_argument('--metadata', type=Path, default=Path(__file__).resolve().parents[2]/'internal/library/ai-runtime-downloads.json')
    parser.add_argument('--pins', type=Path, default=Path(__file__).resolve().parents[2]/'internal/library/ai_index_pins.go')
    parser.add_argument('--report', required=True, type=Path)
    parser.add_argument('--fixture-out', type=Path)
    args = parser.parse_args()
    if os.environ.get('COD_ZIM_RUNTIME_SMOKE') != '1':
        raise SystemExit('Explicit COD_ZIM_RUNTIME_SMOKE=1 is required. No runtime was executed.')
    if platform.system() != 'Darwin' or platform.machine() != 'arm64':
        raise SystemExit('This probe requires actual macOS Apple Silicon; no simulated platform pass.')
    if args.report.exists() or args.fixture_out and args.fixture_out.exists():
        raise SystemExit('Existing output refused.')
    descriptors = json.loads(args.metadata.read_text())['Packages']
    pins = dict(re.findall(r'"([a-z]+-[a-z0-9]+)"\s*:\s*"([a-f0-9]{64})"', args.pins.read_text()))
    report = {'published':False, 'USBWrites':False, 'externalDownloads':False, 'userLibraryRead':False, 'fixture':'One original synthetic article created by the native ARM runtime', 'packages':{}, 'executions':[]}
    with tempfile.TemporaryDirectory(prefix='cod-zim-runtime-smoke-') as td:
        temp = Path(td)
        for target in ('darwin-arm64','darwin-amd64'):
            d = next(x for x in descriptors if x['Target'] == target)
            report['packages'][target] = unpack(args.packages_dir/d['Filename'], d, pins, temp/target)
        script = temp/'probe.mjs'
        script.write_text(PROBE)
        fixture = temp/'synthetic.zim'
        report['executions'].append(probe(temp/'darwin-arm64', fixture, script, mode='create', translated=False, temp=temp))
        report['executions'].append(probe(temp/'darwin-amd64', fixture, script, mode='read', translated=True, temp=temp))
        report['fixtureSHA256'] = digest(fixture)
        report['fixtureBytes'] = fixture.stat().st_size
        if args.fixture_out:
            args.fixture_out.parent.mkdir(parents=True, exist_ok=True)
            with fixture.open('rb') as source, args.fixture_out.open('xb') as dest:
                shutil.copyfileobj(source,dest)
        report['result'] = 'PASS'
    args.report.parent.mkdir(parents=True, exist_ok=True)
    args.report.write_text(json.dumps(report,indent=2)+'\n')
    print(json.dumps(report))


if __name__ == '__main__':
    main()
