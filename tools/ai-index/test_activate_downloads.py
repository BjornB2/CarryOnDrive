import importlib.util,pathlib,unittest,copy
spec=importlib.util.spec_from_file_location('activate_downloads',pathlib.Path(__file__).with_name('activate-downloads.py'));m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
def fixture():
 data={'Version':1,'Published':False,'Packages':[{'Target':t,'URL':f'https://github.com/Bjornb2/CarryOnDrive/releases/download/test/{t}.zip','Size':10,'SHA256':'a'*64,'SourceURL':'https://github.com/Bjornb2/CarryOnDrive/releases/download/test/source.tar.gz','SourceSize':20,'SourceSHA256':'b'*64} for t in sorted(m.TARGETS)]}
 data['AdditionalAssets']=[dict(data['Packages'][0],ID='ai-llama-mac-x64',URL='https://github.com/Bjornb2/CarryOnDrive/releases/download/test/llama.tar.gz')]
 return data
class ActivationTests(unittest.TestCase):
 def test_validates_all_six_and_shared_source_once(self):
  calls=[];data=fixture();out=m.activate(data,lambda *a:calls.append(a));self.assertTrue(out['Published']);self.assertFalse(data['Published']);self.assertEqual(len(calls),7)
 def test_missing_source_refuses_before_activation(self):
  data=fixture();del data['Packages'][0]['SourceSHA256']
  with self.assertRaises(ValueError):m.activate(data,lambda *a:None)
 def test_corrupted_asset_never_enables(self):
  data=fixture()
  def fail(*a):raise ValueError('integrity')
  with self.assertRaises(ValueError):m.activate(data,fail)
  self.assertFalse(data['Published'])
 def test_incomplete_platform_set_refuses(self):
  data=fixture();data['Packages'].pop()
  with self.assertRaises(ValueError):m.activate(data,lambda *a:None)
 def test_nonproject_urls_refused(self):
  with self.assertRaises(ValueError):m.verify_url('https://example.org/a',0,'a'*64)
if __name__=='__main__':unittest.main()
