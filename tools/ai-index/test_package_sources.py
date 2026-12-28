import importlib.util,pathlib,tempfile,subprocess,json,hashlib,unittest,tarfile
TOOL=pathlib.Path(__file__).with_name('package-sources.py')
spec=importlib.util.spec_from_file_location('package_sources',TOOL);m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
class SourceTests(unittest.TestCase):
 def fixture(self,root):
  for name in m.REQUIRED:(root/name).write_text('fixture')
  (root/'SOURCE-COVERAGE.json').write_text(json.dumps({'SourceInputsComplete':True}))
  (root/'input.tar').write_bytes(b'preferred source')
  (root/'SOURCE-DOWNLOADS.json').write_text(json.dumps({'Files':[{'Path':'input.tar','Size':16,'SHA256':hashlib.sha256(b'preferred source').hexdigest()}]}))
 def run_tool(self,root,out):return subprocess.run(['python3',str(TOOL),'--inputs',str(root),'--out',str(out)],capture_output=True,text=True)
 def test_packages_exact_source_and_records_hashes(self):
  with tempfile.TemporaryDirectory() as td:
   root=pathlib.Path(td)/'source';root.mkdir();self.fixture(root);out=root.parent/'bundle.tar.gz';self.assertEqual(self.run_tool(root,out).returncode,0)
   with tarfile.open(out) as t:self.assertEqual(t.extractfile('CarryOnDrive-ai-runtime-source/input.tar').read(),b'preferred source')
   report=json.loads(out.with_suffix('.gz.json').read_text());self.assertTrue(report['ArchiveSourceHashesVerified']);self.assertFalse(report['Published'])
 def test_changed_source_refuses(self):
  with tempfile.TemporaryDirectory() as td:
   root=pathlib.Path(td)/'source';root.mkdir();self.fixture(root);(root/'input.tar').write_bytes(b'corrupted source');out=root.parent/'bundle.tar.gz';self.assertNotEqual(self.run_tool(root,out).returncode,0);self.assertFalse(out.exists())
 def test_incomplete_coverage_refuses(self):
  with tempfile.TemporaryDirectory() as td:
   root=pathlib.Path(td)/'source';root.mkdir();self.fixture(root);(root/'SOURCE-COVERAGE.json').write_text(json.dumps({'SourceInputsComplete':False}));self.assertNotEqual(self.run_tool(root,root.parent/'bundle.tar.gz').returncode,0)
 def test_symlink_refuses(self):
  with tempfile.TemporaryDirectory() as td:
   root=pathlib.Path(td)/'source';root.mkdir();self.fixture(root);(root/'alias').symlink_to(root/'input.tar');self.assertNotEqual(self.run_tool(root,root.parent/'bundle.tar.gz').returncode,0)
if __name__=='__main__':unittest.main()
