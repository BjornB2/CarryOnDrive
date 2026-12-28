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
                data[64:70] = b'PE\0\0\x64\x86'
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
        with self.assertRaisesRegex(ValueError, 'four unique'):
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
        self.assertEqual(len(list(out.glob('*.zip'))), 5)
        for path in out.glob('*.zip'):
            with zipfile.ZipFile(path) as archive:
                self.assertIsNone(archive.testzip())
                metadata = json.loads(archive.read('RELEASE-METADATA.json'))
                is_bundle = metadata['packageTarget'] == m.BUNDLE_TARGET
                self.assertEqual(len(archive.namelist()), 10 if is_bundle else 7)
                self.assertFalse(any('CarryOnData' in name for name in archive.namelist()))
                self.assertFalse(metadata['published'])
                self.assertTrue(metadata['candidate'])
                self.assertEqual(metadata['SPDXLicenseIdentifier'], 'GPL-3.0-only')
                self.assertEqual(metadata['sourceCommit'], SOURCE_COMMIT)
                expected = m.TARGETS.values() if is_bundle else [m.TARGETS[metadata['packageTarget']]]
                for name in expected:
                    self.assertEqual(stat.S_IMODE(archive.getinfo(name).external_attr >> 16), 0o755)
                    self.assertEqual(archive.read(name), (self.build / name).read_bytes())
        checksum_lines = (out / 'SHA256SUMS').read_text().splitlines()
        self.assertEqual(len(checksum_lines), 5)
        for line in checksum_lines:
            digest, name = line.split('  ')
            self.assertEqual(digest, m.sha(out / name))
        report = json.loads((out / 'PACKAGE-REPORT.json').read_text())
        bundle = next(item for item in report['artifacts'] if item['target'] == m.BUNDLE_TARGET)
        self.assertEqual(len(bundle['launchers']), 4)
        self.assertEqual({item['filename'] for item in bundle['launchers']}, set(m.TARGETS.values()))
        self.assertEqual(bundle['sourceCommit'], SOURCE_COMMIT)
        with self.assertRaisesRegex(SystemExit, 'Existing output'):
            self.invoke(out)

    def test_all_platform_bundle_has_common_docs_and_no_unreviewed_material(self):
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
            self.assertEqual(bundle.read('docs/Guide with spaces.md'), b'Shared offline guide\n')
            common = set(single.namelist()) - {'Start Windows.exe', 'RELEASE-METADATA.json'}
            self.assertEqual(set(bundle.namelist()), common | set(m.TARGETS.values()) | {'RELEASE-METADATA.json'})
            for name in common:
                self.assertEqual(bundle.read(name), single.read(name))
                self.assertEqual(stat.S_IMODE(bundle.getinfo(name).external_attr >> 16), 0o644)
            self.assertFalse(any(name.startswith(('Apps/', 'CarryOnData/', 'Software/', 'Models/')) or
                                 name.endswith(('.gguf', '.safetensors')) for name in bundle.namelist()))
            metadata = json.loads(bundle.read('RELEASE-METADATA.json'))
            self.assertFalse(metadata['modelsIncluded'])
            self.assertFalse(metadata['runtimeIncluded'])
            self.assertTrue(metadata['emptyLibrary'])
            self.assertEqual(len(metadata['artifacts']), 4)
            self.assertEqual(metadata['artifact']['target'], m.BUNDLE_TARGET)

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
        with zipfile.ZipFile(out / 'CarryOnDrive-all-platforms.zip') as archive:
            metadata = json.loads(archive.read('RELEASE-METADATA.json'))
            self.assertFalse(metadata['candidate'])
            self.assertFalse(metadata['published'])
            self.assertEqual(metadata['releaseBlockers'], [])


if __name__ == '__main__':
    unittest.main()
