import hashlib
import importlib.util
import io
import json
from pathlib import Path
import tarfile
import tempfile
import unittest

spec = importlib.util.spec_from_file_location('package_e5', Path(__file__).with_name('package-e5.py'))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class E5PackagingTest(unittest.TestCase):
    def test_model_notice_retains_complete_pinned_upstream_mit_text(self):
        pins = json.loads((module.HERE / 'e5-upstream-pins.json').read_text())
        license_bytes = (module.HERE / pins['ModelLicense']['Key']).read_bytes()
        notice = module.model_notice(pins).encode('utf-8')
        self.assertTrue(notice.endswith(license_bytes))
        self.assertIn(b'Permission is hereby granted, free of charge', notice)
        self.assertIn(b'THE SOFTWARE IS PROVIDED "AS IS"', notice)
        self.assertIn(pins['Revision'].encode(), notice)
        self.assertIn(b'Original README.md is retained.', notice)
        self.assertNotIn(pins['ModelLicense']['Key'], [x['Path'] for x in pins['ModelFiles']])

    def test_helper_source_checksums_match_every_recorded_file(self):
        root = module.HERE / 'sqlite-rag'
        rows = (root / 'SHA256SUMS').read_text().splitlines()
        self.assertGreaterEqual(len(rows), 20)
        for row in rows:
            digest, name = row.split('  ', 1)
            self.assertNotEqual(name, 'SHA256SUMS')
            self.assertEqual(hashlib.sha256((root / name).read_bytes()).hexdigest(), digest, name)
        sources = json.loads((root / 'DEPENDENCY-SOURCES.json').read_text())
        self.assertEqual(sources['VersionPin'], 'v1.14.32')
        self.assertEqual(len(sources['FilesInRetainedSourceBundle']), 3)

    def test_pinned_input_tampering_never_fetches_over_existing_file(self):
        with tempfile.TemporaryDirectory() as name:
            cache = Path(name)
            path = cache / 'pinned.bin'
            path.write_bytes(b'changed')
            pin = dict(Key='pinned.bin', Size=7, SHA256=hashlib.sha256(b'correct').hexdigest(), URL='https://invalid.example/never')
            with self.assertRaises(ValueError):
                module.cached(cache, pin, True)
            self.assertEqual(path.read_bytes(), b'changed')

    def test_native_filter_keeps_only_cpu_target_and_code(self):
        with tempfile.TemporaryDirectory() as name:
            root = Path(name)
            tar = root / 'package.tgz'
            entries = ['package/package.json', 'package/dist/index.js', 'package/script/install.js',
                       'package/bin/napi-v6/win32/x64/onnxruntime_binding.node',
                       'package/bin/napi-v6/win32/x64/onnxruntime.dll',
                       'package/bin/napi-v6/win32/x64/DirectML.dll',
                       'package/bin/napi-v6/linux/x64/onnxruntime_binding.node']
            with tarfile.open(tar, 'w:gz') as archive:
                for entry in entries:
                    item = tarfile.TarInfo(entry)
                    item.size = 1
                    archive.addfile(item, io.BytesIO(b'x'))
            module.unpack_package(tar, root / 'out', ('win32', 'x64'))
            actual = sorted(p.relative_to(root / 'out').as_posix() for p in (root / 'out').rglob('*') if p.is_file())
            self.assertEqual(actual, ['bin/napi-v6/win32/x64/onnxruntime.dll', 'bin/napi-v6/win32/x64/onnxruntime_binding.node', 'dist/index.js', 'package.json'])

    def test_unsafe_archive_members_rejected(self):
        for entry, link in [('package/../escape', False), ('/package/escape', False), ('package/link', True)]:
            with self.subTest(entry=entry), tempfile.TemporaryDirectory() as name:
                root = Path(name)
                tar = root / 'unsafe.tgz'
                with tarfile.open(tar, 'w:gz') as archive:
                    item = tarfile.TarInfo(entry)
                    if link:
                        item.type = tarfile.SYMTYPE
                        item.linkname = 'target'
                        archive.addfile(item)
                    else:
                        item.size = 1
                        archive.addfile(item, io.BytesIO(b'x'))
                with self.assertRaises(ValueError):
                    module.unpack_package(tar, root / 'out')


if __name__ == '__main__':
    unittest.main()
