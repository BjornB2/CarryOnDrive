#!/usr/bin/env python3
"""Package four reviewed launchers and one all-platform bundle locally; never publish."""
import argparse
import hashlib
import json
import pathlib
import shutil
import stat
import subprocess
import sys
import zipfile

TARGETS = {
    'macos-universal': 'Start macOS',
    'windows-x64': 'Start Windows.exe',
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
    records = metadata['artifacts']
    artifacts = {record['target']: record for record in records}
    if len(artifacts) != len(records) or set(artifacts) != set(TARGETS):
        raise ValueError('Exactly four unique reviewed platform artifacts are required')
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
                if pe[:4] != b'PE\0\0' or int.from_bytes(pe[4:6], 'little') != 0x8664:
                    raise ValueError('Expected PE AMD64')
            if target.startswith('linux') and (header[:6] != b'\x7fELF\x02\x01' or
                    int.from_bytes(header[18:20], 'little') != (62 if target.endswith('x64') else 183)):
                raise ValueError('Unexpected ELF architecture')
    if sys.platform == 'darwin':
        path = build / TARGETS['macos-universal']
        subprocess.run(['codesign', '--verify', '--strict', '--all-architectures', str(path)], check=True)
        if set(subprocess.check_output(['lipo', '-archs', str(path)], text=True).split()) != {'arm64', 'x86_64'}:
            raise ValueError('Expected both Mac architectures')
    return required, texts, metadata, blockers


def common_documents(project):
    documents = []
    for path in sorted((project / 'docs').rglob('*')):
        if path.is_symlink():
            raise ValueError('Documentation symlink rejected')
        if path.is_file():
            regular(path)
            documents.append((path, path.relative_to(project).as_posix(), 0o644))
    for name in ['README.md', 'SECURITY.md', 'CONTRIBUTING.md', 'COPYING.md',
                 'DATA-SOURCES.md', 'RELEASE-CHECKLIST.md', 'site/assets/PROVENANCE.md',
                 'site/assets/screenshots/manifest.json']:
        path = project / name
        if path.exists():
            regular(path)
            documents.append((path, name, 0o644))
    return documents


def source_commit(plan, artifacts):
    if plan.get('sourceCommit'):
        return plan['sourceCommit']
    provenances = [item.get('sourceProvenance') for item in artifacts]
    if all(isinstance(value, str) and value for value in provenances) and len(set(provenances)) == 1:
        return provenances[0]
    # Historical mixed-source candidates retain exact per-artifact provenance.
    return None


def zip_info(name, mode):
    info = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
    info.create_system = 3
    info.external_attr = (stat.S_IFREG | mode) << 16
    info.compress_type = zipfile.ZIP_DEFLATED
    return info


def package(output, files, metadata, launchers):
    paths = [name for _, name, _ in files]
    if len(set(paths)) != len(paths) or 'RELEASE-METADATA.json' in paths:
        raise ValueError('Duplicate archive input path')
    with zipfile.ZipFile(output, 'x', compression=zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for path, name, mode in files:
            with path.open('rb') as src, archive.open(zip_info(name, mode), 'w') as dst:
                shutil.copyfileobj(src, dst)
        archive.writestr(zip_info('RELEASE-METADATA.json', 0o644),
                         json.dumps(metadata, indent=2) + '\n')
    with zipfile.ZipFile(output) as archive:
        if archive.testzip() is not None:
            raise ValueError('ZIP corruption')
        names = archive.namelist()
        expected = set(paths) | {'RELEASE-METADATA.json'}
        if len(names) != len(expected) or set(names) != expected:
            raise ValueError('Unexpected archive payload')
        if any('/CarryOnData/' in '/' + name for name in names):
            raise ValueError('Unexpected library material')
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
        documents = common_documents(args.project)
    except (ValueError, KeyError, json.JSONDecodeError) as exc:
        raise SystemExit(str(exc))
    if args.check_only:
        print('Reviewed inputs PASS for four individual ZIPs and the all-platform ZIP; no files packaged or published.')
        return
    common = [(required[0], 'LICENSE', 0o644), (required[1], 'THIRD_PARTY_NOTICES.md', 0o644)]
    common += documents
    common += [(path, 'third-party/' + path.relative_to(license_dir).as_posix(), 0o644) for path in texts]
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
                    'thirdPartyLicenses': 'third-party/', 'emptyLibrary': True,
                    'runtimeIncluded': False, 'modelsIncluded': False, 'thirdPartyInventory': inventory}
        files = [(args.build / TARGETS[target], TARGETS[target], 0o755) for target in selected] + common
        try:
            records.append(package(args.out / ('CarryOnDrive-' + package_target + '.zip'),
                                   files, metadata, launchers))
        except ValueError as exc:
            raise SystemExit(str(exc))
    (args.out / 'SHA256SUMS').write_text(''.join(f"{item['sha256']}  {item['filename']}\n" for item in records))
    report = {'published': False, 'candidate': args.candidate, 'releaseBlockers': blockers,
              'sourceCommit': plan.get('sourceCommit'), 'archiveIntegrity': 'PASS',
              'launcherHashes': 'PASS', 'executableModes': 'PASS', 'emptyPayload': 'PASS',
              'allPlatformBundle': 'CarryOnDrive-all-platforms.zip', 'artifacts': records}
    (args.out / 'PACKAGE-REPORT.json').write_text(json.dumps(report, indent=2) + '\n')
    print('Five local candidate packages verified; no upload. Release blockers remain.' if blockers else
          'Five local packages verified, including all-platform bundle; no upload.')


if __name__ == '__main__':
    main()
