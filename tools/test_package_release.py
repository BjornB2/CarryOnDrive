import contextlib
import hashlib
import importlib.util
import io
import json
import pathlib
import shutil
import stat
import tempfile
import unittest
import zipfile
from unittest.mock import patch

here = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location('release_packager', here / 'package-release.py')
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
SOURCE_COMMIT = '1' * 40


class PackageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = pathlib.Path(self.tmp.name).resolve()
        self.project = self.root / 'project'
        self.build = self.root / 'build'
        self.project.mkdir()
        self.build.mkdir()
        (self.project / 'docs').mkdir()
        (self.project / 'third-party').mkdir()
        license_source = next(path for path in [here.parent / 'repository/LICENSE', here.parent / 'LICENSE']
                              if path.is_file())
        shutil.copyfile(license_source, self.project / 'LICENSE')
        for name in ['THIRD_PARTY_NOTICES.md', 'docs/INSTALL.md', 'docs/KNOWN-LIMITATIONS.md',
                     'third-party/example-LICENSE.txt']:
            (self.project / name).write_text('Synthetic packaging fixture only\n')
        artifacts = []
        for target, name in m.TARGETS.items():
            data = bytearray(128)
            if target.startswith('mac'):
                data[:4] = b'\xca\xfe\xba\xbe'
            elif target.startswith('win'):
                data[:2] = b'MZ'
                data[60:64] = (64).to_bytes(4, 'little')
                data[64:70] = b'PE\0\0' + (0xAA64 if target == 'windows-arm64' else 0x8664).to_bytes(2, 'little')
            else:
                data[:6] = b'\x7fELF\x02\x01'
                data[18:20] = (62 if target.endswith('x64') else 183).to_bytes(2, 'little')
            (self.build / name).write_bytes(data)
            artifacts.append({'target': target, 'sha256': hashlib.sha256(data).hexdigest(),
                              'bytes': len(data), 'sourceProvenance': SOURCE_COMMIT})
        self.plan = self.root / 'plan.json'
        self.plan.write_text(json.dumps({'sourceCommit': SOURCE_COMMIT, 'artifacts': artifacts,
                                        'releaseBlockers': ['fixture blocker']}))

    def validate(self, candidate=True):
        with patch.object(m.sys, 'platform', 'linux'):
            return m.inputs(self.project, self.build, self.project / 'third-party', self.plan, candidate)

    def invoke(self, out, candidate=True, check_only=False):
        argv = ['package-release.py', '--project', str(self.project), '--build', str(self.build),
                '--artifact-plan', str(self.plan), '--out', str(out)]
        if candidate:
            argv.append('--candidate')
        if check_only:
            argv.append('--check-only')
        with patch.object(m.sys, 'platform', 'linux'), patch.object(m.sys, 'argv', argv), \
                contextlib.redirect_stdout(io.StringIO()):
            m.main()

    def test_valid_candidate_inputs(self):
        self.assertEqual(len(self.validate()[1]), 1)

    def test_final_refuses_blockers(self):
        with self.assertRaisesRegex(ValueError, 'release blockers'):
            self.validate(False)

    def test_refuses_missing_notices(self):
        (self.project / 'THIRD_PARTY_NOTICES.md').unlink()
        with self.assertRaisesRegex(ValueError, 'regular file'):
            self.validate()

    def test_refuses_modified_gpl(self):
        (self.project / 'LICENSE').write_text('GPL3\n')
        with self.assertRaisesRegex(ValueError, 'official GPLv3'):
            self.validate()

    def test_refuses_symlink_license(self):
        (self.project / 'third-party/link').symlink_to(self.project / 'LICENSE')
        with self.assertRaisesRegex(ValueError, 'symlink'):
            self.validate()

    def test_refuses_changed_launcher(self):
        (self.build / 'Start Linux x64').write_bytes(b'changed')
        with self.assertRaisesRegex(ValueError, 'hash differs'):
            self.validate()

    def test_refuses_duplicate_or_missing_platform(self):
        plan = json.loads(self.plan.read_text())
        plan['artifacts'].append(plan['artifacts'][0])
        self.plan.write_text(json.dumps(plan))
        with self.assertRaisesRegex(ValueError, 'five unique'):
            self.validate()

    def test_refuses_inconsistent_declared_source(self):
        plan = json.loads(self.plan.read_text())
        plan['artifacts'][0]['sourceProvenance'] = '2' * 40
        self.plan.write_text(json.dumps(plan))
        with self.assertRaisesRegex(ValueError, 'declared source commit'):
            self.validate()

    def test_candidate_archive_payload_modes_and_checksums(self):
        out = self.root / 'output'
        self.invoke(out)
        self.assertEqual(len(list(out.glob('*.zip'))), 6)
        report = json.loads((out / 'PACKAGE-REPORT.json').read_text())
        self.assertFalse(report['published'])
        self.assertTrue(report['candidate'])
        self.assertEqual(report['SPDXLicenseIdentifier'], 'GPL-3.0-only')
        for artifact in report['artifacts']:
            path = out / artifact['filename']
            with zipfile.ZipFile(path) as archive:
                self.assertIsNone(archive.testzip())
                is_bundle = artifact['target'] == m.BUNDLE_TARGET
                expected = set(m.TARGETS.values()) if is_bundle else {m.TARGETS[artifact['target']]}
                self.assertEqual(set(archive.namelist()), expected | {'README.txt'})
                self.assertEqual(len(archive.namelist()), 6 if is_bundle else 2)
                self.assertTrue(all('/' not in name for name in archive.namelist()))
                self.assertEqual(artifact['sourceCommit'], SOURCE_COMMIT)
                readme = archive.read('README.txt')
                self.assertIn((self.project / 'LICENSE').read_bytes(), readme)
                self.assertIn((self.project / 'third-party/example-LICENSE.txt').read_bytes(), readme)
                self.assertLess(readme.index(b'GET STARTED'), readme.index(b'LEGAL NOTICES'))
                self.assertEqual(stat.S_IMODE(archive.getinfo('README.txt').external_attr >> 16), 0o644)
                for name in expected:
                    self.assertEqual(stat.S_IMODE(archive.getinfo(name).external_attr >> 16), 0o755)
                    self.assertEqual(archive.read(name), (self.build / name).read_bytes())
        checksum_lines = (out / 'SHA256SUMS').read_text().splitlines()
        self.assertEqual(len(checksum_lines), 6)
        for line in checksum_lines:
            digest, name = line.split('  ')
            self.assertEqual(digest, m.sha(out / name))
        bundle = next(item for item in report['artifacts'] if item['target'] == m.BUNDLE_TARGET)
        self.assertEqual(len(bundle['launchers']), 5)
        self.assertEqual({item['filename'] for item in bundle['launchers']}, set(m.TARGETS.values()))
        with self.assertRaisesRegex(SystemExit, 'Existing output'):
            self.invoke(out)

    def test_only_launchers_and_readme_no_unreviewed_material(self):
        (self.project / 'docs/Guide with spaces.md').write_text('Shared offline guide\n')
        (self.build / 'model.gguf').write_bytes(b'not included')
        (self.build / 'CarryOnData').mkdir()
        (self.build / 'CarryOnData/personal.txt').write_text('not included')
        (self.build / 'Apps').mkdir()
        (self.build / 'Apps/runtime.bin').write_bytes(b'not included')
        out = self.root / 'output with spaces'
        self.invoke(out)
        with zipfile.ZipFile(out / 'CarryOnDrive-all-platforms.zip') as bundle, \
                zipfile.ZipFile(out / 'CarryOnDrive-windows-x64.zip') as single:
            self.assertEqual(set(bundle.namelist()), set(m.TARGETS.values()) | {'README.txt'})
            self.assertEqual(set(single.namelist()), {'Start Windows.exe', 'README.txt'})
            self.assertEqual(bundle.read('README.txt'), single.read('README.txt'))
            self.assertNotIn(b'Shared offline guide', bundle.read('README.txt'))
        report = json.loads((out / 'PACKAGE-REPORT.json').read_text())
        self.assertFalse(report['modelsIncluded'])
        self.assertFalse(report['runtimeIncluded'])
        self.assertEqual(report['emptyPayload'], 'PASS')

    def test_embedded_runtime_notices_required_and_reported(self):
        data = json.loads(self.plan.read_text())
        data['bundledAIRuntimes'] = True
        self.plan.write_text(json.dumps(data))
        with self.assertRaisesRegex(ValueError, 'Missing nonempty regular file'):
            self.validate()
        dossier = self.project / 'third-party/bundled-ai'
        entries = []
        for target in ['darwin-arm64', 'darwin-amd64', 'windows-amd64', 'linux-amd64', 'linux-arm64']:
            for family in ['indexer', 'e5']:
                raw = ('Reviewed runtime notice ' + target + family).encode()
                path = dossier / target / family / 'COD-DISTRIBUTION-NOTICES.txt'
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(raw)
                entries.append({'target': target, 'family': family, 'path': path.name, 'bytes': len(raw), 'sha256': hashlib.sha256(raw).hexdigest()})
        (dossier / 'inventory.json').write_text(json.dumps({'modelOrBinaryPayloadIncluded': False, 'files': entries}))
        out = self.root / 'embedded-output'
        self.invoke(out)
        report = json.loads((out / 'PACKAGE-REPORT.json').read_text())
        self.assertTrue(report['runtimeIncluded'])
        self.assertFalse(report['externalRuntimeFilesIncluded'])
        self.assertFalse(report['modelsIncluded'])
        with zipfile.ZipFile(out / 'CarryOnDrive-all-platforms.zip') as archive:
            readme = archive.read('README.txt')
            self.assertIn(b'The Mac, Windows x64 and Linux launchers include their matching E5 indexing runtime', readme)
            self.assertIn(b'one shared E5 model directly from its maker', readme)
            self.assertIn(b'Skip this version', readme)
            self.assertIn(b'Reviewed runtime notice darwin-arm64indexer', readme)
        entries[0]['sha256'] = '0' * 64
        (dossier / 'inventory.json').write_text(json.dumps({'modelOrBinaryPayloadIncluded': False, 'files': entries}))
        with self.assertRaisesRegex(ValueError, 'notice identity differs'):
            self.validate()

    def test_complete_notices_only_exact_duplicates_combined(self):
        identical = b'Copyright Synthetic Authors\nUnique preserved license text\r\n'
        distinct = identical.replace(b'\r\n', b'\n')
        (self.project / 'third-party/first.txt').write_bytes(identical)
        (self.project / 'third-party/second.txt').write_bytes(identical)
        (self.project / 'third-party/different-newline.txt').write_bytes(distinct)
        required, texts, plan, _ = self.validate()
        readme, summary = m.readme_text(self.project, self.project / 'third-party', texts, plan)
        self.assertEqual(readme.count(identical), 1)
        self.assertEqual(readme.count(distinct), 1)
        for name in ['first.txt', 'second.txt', 'different-newline.txt']:
            self.assertIn(('third-party/' + name).encode(), readme)
        self.assertGreaterEqual(summary['exactDuplicatesCombined'], 1)
        self.assertEqual(summary['sourceNoticeFiles'], len(texts) + 2)

    def test_release_links_are_pinned_to_valid_tag(self):
        required, texts, plan, _ = self.validate()
        plan['applicationReleaseTag'] = 'v1.0.4'
        readme, _ = m.readme_text(self.project, self.project / 'third-party', texts, plan)
        self.assertIn(b'/releases/tag/v1.0.4', readme)
        self.assertIn(b'/releases/download/v1.0.4/CarryOnDrive-source-v1.0.4.tar.gz', readme)
        plan['applicationReleaseTag'] = '../unreviewed'
        with self.assertRaisesRegex(ValueError, 'release tag'):
            m.readme_text(self.project, self.project / 'third-party', texts, plan)

    def test_check_only_creates_no_outputs(self):
        out = self.root / 'not created'
        self.invoke(out, check_only=True)
        self.assertFalse(out.exists())

    def test_no_blocker_packaging_still_does_not_claim_publication(self):
        plan = json.loads(self.plan.read_text())
        plan['releaseBlockers'] = []
        self.plan.write_text(json.dumps(plan))
        out = self.root / 'final-input-fixture'
        self.invoke(out, candidate=False)
        report = json.loads((out / 'PACKAGE-REPORT.json').read_text())
        self.assertFalse(report['candidate'])
        self.assertFalse(report['published'])
        self.assertEqual(report['releaseBlockers'], [])


if __name__ == '__main__':
    unittest.main()
