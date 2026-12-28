import importlib.util
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location('prepare_pages', Path(__file__).with_name('prepare-pages.py'))
pages = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pages)


class PagesTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.source = self.root / 'site'
        self.source.mkdir()
        self.original = '<html><head><title>Fixture</title></head><body>Fixture</body></html>'
        (self.source / 'index.html').write_text(self.original)
        self.out = self.root / 'artifact'
        self.url = 'https://analytics.example.invalid/script.js'
        self.identity = '11111111-2222-4333-8444-555555555555'

    def test_injects_only_the_artifact(self):
        self.assertTrue(pages.build(self.source, self.out, self.url, self.identity, True))
        result = (self.out / 'index.html').read_text()
        self.assertIn('defer data-cod-deploy-analytics', result)
        self.assertIn(self.url, result)
        self.assertIn(self.identity, result)
        self.assertEqual((self.source / 'index.html').read_text(), self.original)

    def test_local_preview_can_omit_analytics(self):
        self.assertFalse(pages.build(self.source, self.out))
        self.assertEqual((self.out / 'index.html').read_text(), self.original)

    def test_required_configuration_fails_before_writing(self):
        with self.assertRaises(ValueError):
            pages.build(self.source, self.out, require_analytics=True)
        self.assertFalse(self.out.exists())

    def test_refuses_unsafe_or_incomplete_configuration(self):
        for url, identity in [('http://example.invalid/a', self.identity),
                              ('https://user:pass@example.invalid/a', self.identity),
                              ('https://example.invalid/\na', self.identity),
                              (self.url, 'invalid')]:
            with self.subTest(url=url):
                with self.assertRaises(ValueError):
                    pages.build(self.source, self.out, url, identity)
                self.assertFalse(self.out.exists())

    def test_refuses_existing_or_nested_output(self):
        self.out.mkdir()
        with self.assertRaises(ValueError):
            pages.build(self.source, self.out)
        with self.assertRaises(ValueError):
            pages.build(self.source, self.source / 'artifact')


if __name__ == '__main__':
    unittest.main()
