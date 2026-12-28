#!/usr/bin/env python3
"""Verify already-published release assets before enabling their download metadata.

This tool performs read-only HTTPS downloads and writes a NEW reviewed definition
file. It never uploads, creates a release, pushes, or modifies a CarryOn drive.
"""
import argparse,hashlib,json,pathlib,urllib.request,urllib.parse,os
TARGETS={'darwin-arm64','darwin-amd64','linux-amd64','linux-arm64','windows-amd64'}
def verify_url(url,size,digest):
 if not url.startswith('https://github.com/Bjornb2/CarryOnDrive/releases/download/'):
  raise ValueError('Only the intended project release URLs can be activated')
 h=hashlib.sha256();count=0
 with urllib.request.urlopen(urllib.request.Request(url,headers={'User-Agent':'CarryOnDrive-release-verification'}),timeout=60) as response:
  if response.status!=200:raise ValueError('Published asset is unavailable')
  while block:=response.read(1024*1024):
   count+=len(block)
   if count>size:raise ValueError('Published asset exceeds its reviewed size')
   h.update(block)
 if count!=size or h.hexdigest()!=digest:raise ValueError('Published asset differs from reviewed bytes')
def activate(definitions,verify=verify_url):
 data=json.loads(json.dumps(definitions));records=data.get('Packages',[])
 if data.get('Version')!=1 or {x.get('Target') for x in records}!=TARGETS or len(records)!=5:
  raise ValueError('Five reviewed platform records are required')
 extras=data.get('AdditionalAssets',[])
 if len(extras)!=1 or extras[0].get('ID')!='ai-llama-mac-x64':
  raise ValueError('The reviewed Intel Mac runtime asset is also required')
 sources=set()
 for record in records+extras:
  if record.get('SourceSize',0)<=0 or len(record.get('SourceSHA256',''))!=64:
   raise ValueError('The completed matching source archive must be bound first')
  verify(record['URL'],record['Size'],record['SHA256']);sources.add((record['SourceURL'],record['SourceSize'],record['SourceSHA256']))
 if len(sources)!=1:raise ValueError('Runtime records must share the same reviewed source bundle')
 for args in sources:verify(*args)
 data['Published']=True
 return data

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--definitions',type=pathlib.Path,required=True);p.add_argument('--out',type=pathlib.Path,required=True);a=p.parse_args()
 if a.out.exists():raise SystemExit('Existing output refused')
 try:data=activate(json.loads(a.definitions.read_text()))
 except (ValueError,KeyError,OSError) as exc:raise SystemExit('Activation refused: '+str(exc))
 a.out.parent.mkdir(parents=True,exist_ok=True)
 with a.out.open('x') as f:json.dump(data,f,indent=2);f.write('\n');f.flush();os.fsync(f.fileno())
 print('All five indexer assets, Intel Mac runtime and their matching source verified; review the new Published:true metadata before building the public release.')
if __name__=='__main__':main()
