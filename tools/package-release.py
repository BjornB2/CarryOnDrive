#!/usr/bin/env python3
"""Package five reviewed launchers and one all-platform bundle locally; never publish."""
import argparse
import hashlib
import json
import pathlib
import re
import shutil
import stat
import subprocess
import sys
import time
import zipfile

TARGETS = {
    'macos-universal': 'Start macOS',
    'windows-x64': 'Start Windows.exe',
    'windows-arm64': 'Start Windows ARM64.exe',
    'linux-x64': 'Start Linux x64',
    'linux-arm64': 'Start Linux ARM64',
}
BUNDLE_TARGET = 'all-platforms'
GPL3_SHA256 = '3972dc9744f6499f0f9b2dbf76696f2ae7ad8af9b23dde66d6af86c9dfb36986'


def sha(path):
    h = hashlib.sha256()
    with path.open('rb') as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b''):
            h.update(block)
    return h.hexdigest()


def regular(path):
    if path.is_symlink() or not path.is_file() or path.stat().st_size == 0:
        raise ValueError('Missing nonempty regular file: ' + path.name)
    if any(parent.is_symlink() for parent in path.parents):
        raise ValueError('Symlink parent rejected')


def inputs(project, build, licenses, plan, candidate):
    required = [project / 'LICENSE', project / 'THIRD_PARTY_NOTICES.md',
                project / 'docs/INSTALL.md', project / 'docs/KNOWN-LIMITATIONS.md']
    for path in required:
        regular(path)
    if sha(required[0]) != GPL3_SHA256:
        raise ValueError('LICENSE must match the reviewed unmodified official GPLv3 text')
    if not licenses.is_dir() or licenses.is_symlink():
        raise ValueError('Missing reviewed third-party dossier directory')
    texts = []
    for path in sorted(licenses.rglob('*')):
        if path.is_symlink():
            raise ValueError('Third-party symlink rejected')
        if path.is_file():
            regular(path)
            texts.append(path)
    if not texts:
        raise ValueError('Empty third-party dossier rejected')
    regular(plan)
    metadata = json.loads(plan.read_text())
    if metadata.get('bundledAIRuntimes'):
        dossier = licenses / 'bundled-ai/inventory.json'
        regular(dossier)
        notices = json.loads(dossier.read_text())
        if notices.get('modelOrBinaryPayloadIncluded') is not False or not notices.get('files'):
            raise ValueError('Missing reviewed text-only embedded runtime notice dossier')
        expected = {(target, family) for target in ['darwin-arm64', 'darwin-amd64', 'windows-amd64', 'linux-amd64', 'linux-arm64'] for family in ['indexer', 'e5']}
        covered = set()
        for entry in notices['files']:
            relative = pathlib.PurePosixPath(entry['path'])
            key = (entry['target'], entry['family'])
            if key not in expected or relative.is_absolute() or '..' in relative.parts or '\\' in entry['path'] or ':' in entry['path']:
                raise ValueError('Unsafe embedded runtime notice entry')
            path = licenses / 'bundled-ai' / entry['target'] / entry['family'] / pathlib.Path(*relative.parts)
            regular(path)
            if path.stat().st_size != entry['bytes'] or sha(path) != entry['sha256']:
                raise ValueError('Embedded runtime notice identity differs')
            if entry['path'] == 'COD-DISTRIBUTION-NOTICES.txt':
                covered.add(key)
        if covered != expected:
            raise ValueError('Incomplete embedded runtime notice coverage')
    records = metadata['artifacts']
    artifacts = {record['target']: record for record in records}
    if len(artifacts) != len(records) or set(artifacts) != set(TARGETS):
        raise ValueError('Exactly five unique reviewed platform artifacts are required')
    blockers = metadata.get('releaseBlockers', metadata.get('remainingGates', []))
    if blockers and not candidate:
        raise ValueError('Unresolved release blockers; only explicit --candidate packaging is permitted')
    for target, name in TARGETS.items():
        path = build / name
        regular(path)
        artifact = artifacts[target]
        if sha(path) != artifact['sha256']:
            raise ValueError('Launcher hash differs from reviewed artifact plan: ' + name)
        if not artifact.get('sourceProvenance'):
            raise ValueError('Missing reviewed source provenance: ' + name)
        declared = metadata.get('sourceCommit')
        provenance = artifact['sourceProvenance']
        if declared and isinstance(provenance, str) and provenance != declared:
            raise ValueError('Artifact source provenance differs from declared source commit: ' + name)
        if artifact.get('bytes') is not None and artifact['bytes'] != path.stat().st_size:
            raise ValueError('Launcher size differs from reviewed artifact plan: ' + name)
        with path.open('rb') as stream:
            header = stream.read(64)
            if target.startswith('macos') and header[:4] not in [b'\xca\xfe\xba\xbe', b'\xca\xfe\xba\xbf']:
                raise ValueError('Expected universal Mach-O')
            if target.startswith('windows'):
                if header[:2] != b'MZ':
                    raise ValueError('Expected PE executable')
                stream.seek(int.from_bytes(header[60:64], 'little'))
                pe = stream.read(6)
                if pe[:4] != b'PE\0\0' or int.from_bytes(pe[4:6], 'little') != (0xAA64 if target == 'windows-arm64' else 0x8664):
                    raise ValueError('Unexpected PE architecture')
            if target.startswith('linux') and (header[:6] != b'\x7fELF\x02\x01' or
                    int.from_bytes(header[18:20], 'little') != (62 if target.endswith('x64') else 183)):
                raise ValueError('Unexpected ELF architecture')
    if sys.platform == 'darwin':
        path = build / TARGETS['macos-universal']
        subprocess.run(['codesign', '--verify', '--strict', '--all-architectures', str(path)], check=True)
        if set(subprocess.check_output(['lipo', '-archs', str(path)], text=True).split()) != {'arm64', 'x86_64'}:
            raise ValueError('Expected both Mac architectures')
    return required, texts, metadata, blockers


def readme_text(project, licenses, texts, plan):
    """Keep the install folder minimal while retaining every notice offline."""
    tag = plan.get('applicationReleaseTag', '')
    if tag and not re.fullmatch(r'v(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)', tag):
        raise ValueError('Invalid application release tag')
    repo = 'https://github.com/BjornB2/CarryOnDrive'
    release = repo + ('/releases/tag/' + tag if tag else '/releases/latest')
    source = (repo + '/releases/download/' + tag + '/CarryOnDrive-source-' + tag + '.tar.gz'
              if tag else repo)
    intro = f"""CarryOnDrive{(' ' + tag) if tag else ''}

GET STARTED
1. Extract the ZIP. Keep all five launchers together when switching computers.
2. Copy the files to the root of a fast USB drive, or a folder on internal storage.
   For a drive shared by macOS, Windows and Linux, use exFAT.
   Use an SSD or a fast USB drive; slow promotional sticks and old USB 2 drives
   are unsuitable for large collections and local AI. Formatting erases a drive.
3. Run the launcher for this computer:
   Start macOS           - Apple Silicon or Intel Mac
   Start Windows.exe     - Windows x64
   Start Windows ARM64.exe - Windows ARM64 (experimental; no built-in AI runtime)
   Start Linux x64       - Linux x64
   Start Linux ARM64     - Linux ARM64
   On Linux, allow execution of the matching file if required.
4. Keep the launcher window open. It prints the address to reopen in your browser.
5. Choose content while online; read and search it later without internet.
   The initial installation contains no downloaded material or AI models.

UPDATING: close the app and replace the launcher files. KEEP CarryOnData.
Do not overwrite or delete CarryOnData: it holds your content, models, indexes
and settings. Keep all five launchers together when switching computers.

AI INDEXES: new sources use multilingual E5-small. Existing Nomic indexes and
partial jobs remain usable; updating does not reset them or start a full rebuild.
To rebuild selected existing sources, open AI index > Reindex existing sources.
Choose sources or languages, confirm, then start/resume indexing when you want.
The old index remains usable while its E5 replacement is incomplete. Keep extra
space for both indexes. The Mac, Windows x64 and Linux launchers include their matching E5 indexing runtime;
the universal Mac launcher includes both Mac architectures. Choose indexing in
the app to download one shared E5 model directly from its maker. That same model
works on those supported AI platforms. Windows ARM64 has no built-in chat or E5 runtime. Do not download model files manually from GitHub.
Indexing adapts bounded CPU threads and commit batches to available resources;
8 GB total RAM is a baseline, not a fixed limit. Browser/chat needs also count.
Existing Nomic jobs retain their original compatible model and runtime choices.

Portable setup can prepare Microsoft's unchanged Visual C++ installer directly
from Microsoft on any OS. Windows can use that prepared copy without internet,
with normal signature/trust checks and explicit Microsoft EULA/UAC approval.
Preparing its file does not install it or execute it on another computer.
The installer is not redistributed inside these launchers. The Mac launcher is
not Apple-notarized. Chat models/engines remain separate download choices.

APP UPDATES: 'Skip this version' remembers the offered version after restart.
A newer version can be shown again. The skipped download stays in Updates.

Website: https://bjornb2.github.io/CarryOnDrive/
Release and checksums: {release}
Matching source code: {source}
Help and bug reports: {repo}/issues

LEGAL NOTICES (offline copy)
Original CarryOnDrive code: GPL-3.0-only; no warranty. Full terms follow.
The complete source archive and documentation are on the release page above.
The notice collection below is broader than the components embedded in a launcher.
Identical texts appear once, with every original source listed. No unique notice
is omitted. Separate content and runtime downloads retain their own licences.

"""
    groups = []
    by_digest = {}
    entries = [(project / 'LICENSE', 'LICENSE'),
               (project / 'THIRD_PARTY_NOTICES.md', 'THIRD_PARTY_NOTICES.md')]
    entries += [(path, 'third-party/' + path.relative_to(licenses).as_posix()) for path in texts]
    for path, name in entries:
        data = path.read_bytes()
        # README.txt must remain readable text; never silently alter legal bytes.
        try:
            data.decode('utf-8')
        except UnicodeDecodeError as exc:
            raise ValueError('Non-UTF-8 legal notice requires review: ' + name) from exc
        digest = hashlib.sha256(data).hexdigest()
        group = next((item for item in by_digest.get(digest, []) if item['data'] == data), None)
        if group is None:
            group = {'data': data, 'sources': [], 'sha256': digest}
            groups.append(group)
            by_digest.setdefault(digest, []).append(group)
        group['sources'].append(name)
    result = bytearray(intro.encode('utf-8'))
    for group in groups:
        result.extend(('=' * 72 + '\nSources: ' + '\n         '.join(group['sources']) + '\n' +
                       '=' * 72 + '\n').encode('utf-8'))
        result.extend(group['data'])
        result.extend(b'\n\n')
    return bytes(result), {'sourceNoticeFiles': len(entries), 'uniqueNoticeTexts': len(groups),
                           'exactDuplicatesCombined': len(entries) - len(groups)}


def source_commit(plan, artifacts):
    if plan.get('sourceCommit'):
        return plan['sourceCommit']
    provenances = [item.get('sourceProvenance') for item in artifacts]
    if all(isinstance(value, str) and value for value in provenances) and len(set(provenances)) == 1:
        return provenances[0]
    # Historical mixed-source candidates retain exact per-artifact provenance.
    return None


def zip_info(name, mode, timestamp):
    # Preserve the actual launcher build time; ZIP stores local time to two seconds.
    info = zipfile.ZipInfo(name, date_time=time.localtime(timestamp)[:6])
    info.create_system = 3
    info.external_attr = (stat.S_IFREG | mode) << 16
    info.compress_type = zipfile.ZIP_DEFLATED
    return info


def package(output, files, readme, metadata, launchers):
    paths = [name for _, name, _ in files]
    if len(set(paths)) != len(paths) or set(paths) != {item['filename'] for item in launchers}:
        raise ValueError('Unexpected or duplicate archive input path')
    with zipfile.ZipFile(output, 'x', compression=zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for path, name, mode in files:
            with path.open('rb') as src, archive.open(zip_info(name, mode, path.stat().st_mtime), 'w') as dst:
                shutil.copyfileobj(src, dst)
        archive.writestr(zip_info('README.txt', 0o644, time.time()), readme)
    with zipfile.ZipFile(output) as archive:
        if archive.testzip() is not None:
            raise ValueError('ZIP corruption')
        names = archive.namelist()
        expected = set(paths) | {'README.txt'}
        if len(names) != len(expected) or set(names) != expected or any('/' in name for name in names):
            raise ValueError('Unexpected archive payload')
        if archive.read('README.txt') != readme or stat.S_IMODE(archive.getinfo('README.txt').external_attr >> 16) != 0o644:
            raise ValueError('README content or mode changed')
        for record in launchers:
            name = record['filename']
            if stat.S_IMODE(archive.getinfo(name).external_attr >> 16) != 0o755:
                raise ValueError('Launcher executable mode lost')
            h = hashlib.sha256()
            with archive.open(name) as stream:
                for block in iter(lambda: stream.read(1024 * 1024), b''):
                    h.update(block)
            if h.hexdigest() != record['sha256']:
                raise ValueError('Archived launcher changed')
    return {'filename': output.name, 'sha256': sha(output), 'bytes': output.stat().st_size,
            'target': metadata['packageTarget'], 'candidate': metadata['candidate'],
            'sourceCommit': metadata['sourceCommit'], 'launchers': launchers,
            'archiveFileCount': len(expected)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--build', type=pathlib.Path, required=True)
    parser.add_argument('--project', type=pathlib.Path, required=True)
    parser.add_argument('--licenses', type=pathlib.Path)
    parser.add_argument('--artifact-plan', type=pathlib.Path, required=True)
    parser.add_argument('--out', type=pathlib.Path, required=True)
    parser.add_argument('--candidate', action='store_true')
    parser.add_argument('--check-only', action='store_true')
    args = parser.parse_args()
    if args.out.exists():
        raise SystemExit('Existing output refused')
    license_dir = args.licenses or args.project / 'third-party'
    try:
        required, texts, plan, blockers = inputs(args.project, args.build, license_dir,
                                               args.artifact_plan, args.candidate)
        readme, notice_summary = readme_text(args.project, license_dir, texts, plan)
    except (ValueError, KeyError, json.JSONDecodeError) as exc:
        raise SystemExit(str(exc))
    if args.check_only:
        print('Reviewed inputs PASS for five individual ZIPs and the all-platform ZIP; no files packaged or published.')
        return
    by_target = {item['target']: item for item in plan['artifacts']}
    inventory = [{'path': path.relative_to(license_dir).as_posix(), 'sha256': sha(path)} for path in texts]
    args.out.mkdir(parents=True)
    records = []
    groups = [(target, [target]) for target in TARGETS] + [(BUNDLE_TARGET, list(TARGETS))]
    for package_target, selected in groups:
        artifacts = [by_target[target] for target in selected]
        launchers = [{'target': target, 'filename': TARGETS[target], 'sha256': by_target[target]['sha256'],
                      'bytes': (args.build / TARGETS[target]).stat().st_size,
                      'architectures': by_target[target].get('architectures'),
                      'sourceProvenance': by_target[target]['sourceProvenance']} for target in selected]
        commit = source_commit(plan, artifacts)
        artifact = artifacts[0] if package_target != BUNDLE_TARGET else {
            'target': BUNDLE_TARGET, 'launchers': [item['filename'] for item in launchers],
            'sourceProvenance': commit or {target: by_target[target]['sourceProvenance'] for target in selected},
        }
        metadata = {'schemaVersion': 1, 'SPDXLicenseIdentifier': 'GPL-3.0-only',
                    'published': False, 'candidate': args.candidate, 'releaseBlockers': blockers,
                    'packageTarget': package_target, 'sourceCommit': commit,
                    'artifact': artifact, 'artifacts': artifacts,
                    'thirdPartyLicenses': 'README.txt', 'emptyLibrary': True,
                    'runtimeIncluded': bool(plan.get('bundledAIRuntimes')), 'externalRuntimeFilesIncluded': False, 'modelsIncluded': False, 'thirdPartyInventory': inventory}
        files = [(args.build / TARGETS[target], TARGETS[target], 0o755) for target in selected]
        try:
            records.append(package(args.out / ('CarryOnDrive-' + package_target + '.zip'),
                                   files, readme, metadata, launchers))
        except ValueError as exc:
            raise SystemExit(str(exc))
    (args.out / 'SHA256SUMS').write_text(''.join(f"{item['sha256']}  {item['filename']}\n" for item in records))
    report = {'published': False, 'candidate': args.candidate, 'releaseBlockers': blockers,
              'sourceCommit': plan.get('sourceCommit'), 'archiveIntegrity': 'PASS',
              'launcherHashes': 'PASS', 'executableModes': 'PASS', 'emptyPayload': 'PASS',
              'allPlatformBundle': 'CarryOnDrive-all-platforms.zip',
              'readmeBytes': len(readme), 'noticeCollection': notice_summary,
              'SPDXLicenseIdentifier': 'GPL-3.0-only', 'thirdPartyLicenses': 'README.txt',
              'runtimeIncluded': bool(plan.get('bundledAIRuntimes')), 'externalRuntimeFilesIncluded': False, 'modelsIncluded': False,
              'thirdPartyInventory': inventory, 'artifacts': records}
    (args.out / 'PACKAGE-REPORT.json').write_text(json.dumps(report, indent=2) + '\n')
    print('Six local candidate packages verified; no upload. Release blockers remain.' if blockers else
          'Six local packages verified, including all-platform bundle; no upload.')


if __name__ == '__main__':
    main()
