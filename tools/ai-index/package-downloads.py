#!/usr/bin/env python3
"""Create deterministic verified runtime download archives. Never modify inputs or publish."""
import argparse,hashlib,json,pathlib,stat,zipfile,os
TARGETS=('darwin-arm64','darwin-amd64','linux-amd64','linux-arm64','windows-amd64')
def sha(path):
 with path.open('rb') as f:return hashlib.file_digest(f,'sha256').hexdigest()
def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--runtimes',type=pathlib.Path,required=True);p.add_argument('--out',type=pathlib.Path,required=True);p.add_argument('--definitions',type=pathlib.Path,required=True);p.add_argument('--tag',default='v1.0.0-rc.1');p.add_argument('--notice',type=pathlib.Path,required=True);p.add_argument('--intel-archive',type=pathlib.Path);a=p.parse_args()
 if a.out.exists():raise SystemExit('Refusing to overwrite an existing output directory')
 a.out.mkdir(parents=True);records=[]
 pins={}
 import re
 for target,digest in re.findall(r'"([a-z]+-[a-z0-9]+)":\s*"([a-f0-9]{64})"',(pathlib.Path(__file__).resolve().parents[2]/'internal/library/ai_index_pins.go').read_text()):pins[target]=digest
 for target in TARGETS:
  root=a.runtimes/('indexer-'+target);manifest=root/'runtime-manifest.json';raw=manifest.read_bytes();assert hashlib.sha256(raw).hexdigest()==pins[target],target
  doc=json.loads(raw);notice=a.notice.read_bytes();notice_sha=hashlib.sha256(notice).hexdigest();items=doc['Files']+[{'Path':'runtime-manifest.json','Size':len(raw),'SHA256':pins[target]},{'Path':'COD-DISTRIBUTION-NOTICES.txt','Size':len(notice),'SHA256':notice_sha}]
  filename='CarryOnDrive-ai-indexer-'+target+'.zip';out=a.out/filename;seen=set();total=0
  with zipfile.ZipFile(out,'x',compression=zipfile.ZIP_DEFLATED,compresslevel=6,allowZip64=True) as z:
   for item in sorted(items,key=lambda v:v['Path']):
    rel=item['Path'];parts=pathlib.PurePosixPath(rel).parts
    assert rel not in seen and not rel.startswith('/') and '\\' not in rel and all(v not in ('','.','..') for v in parts),rel;seen.add(rel)
    f=a.notice if rel=='COD-DISTRIBUTION-NOTICES.txt' else root.joinpath(*parts);before=f.stat();assert not f.is_symlink() and stat.S_ISREG(before.st_mode) and before.st_size==item['Size'],rel
    for parent in f.parents:
     if parent==root or rel=='COD-DISTRIBUTION-NOTICES.txt':break
     assert not parent.is_symlink(),rel
    mode=0o755 if parts[-1] in {'node','node.exe','ollama','ollama.exe','sqlite-rag','sqlite-rag.exe','llama-server','llama-server.exe','llama-quantize','llama-quantize.exe'} else 0o644
    info=zipfile.ZipInfo(rel,(2026,1,1,0,0,0));info.create_system=3;info.external_attr=(stat.S_IFREG|mode)<<16;info.compress_type=zipfile.ZIP_DEFLATED
    h=hashlib.sha256();size=0
    with f.open('rb') as src,z.open(info,'w',force_zip64=before.st_size>=2**31) as dst:
     while b:=src.read(1024*1024):h.update(b);size+=len(b);dst.write(b)
    after=f.stat();assert (before.st_size,before.st_mtime_ns)==(after.st_size,after.st_mtime_ns),rel
    assert size==item['Size'] and h.hexdigest()==item['SHA256'],rel;total+=size
  with zipfile.ZipFile(out) as z:
   assert len(z.infolist())==len(items) and z.testzip() is None
  record={'ID':'ai-indexer-'+target,'Target':target,'Platform':target,'Filename':filename,'URL':f'https://github.com/Bjornb2/CarryOnDrive/releases/download/{a.tag}/{filename}','Size':out.stat().st_size,'SHA256':sha(out),'UnpackedSize':total,'ManifestSHA256':pins[target],'FileCount':len(items),'NoticeSHA256':notice_sha,'NoticeSize':len(notice),'SourceURL':f'https://github.com/Bjornb2/CarryOnDrive/releases/download/{a.tag}/CarryOnDrive-ai-runtime-corresponding-source.tar.gz'}
  records.append(record);print(target,record['Size'],record['SHA256'],flush=True)
 result={'Version':1,'ReleaseTag':a.tag,'Published':False,'Packages':records}
 if a.intel_archive:
  intel=a.intel_archive;expected='8a1abb37cd0a3c53cdd54c96b803f3830b77d977b4779b7202c81489c6474edd';filename='llama-b13646-bin-macos-x64-local.tar.gz'
  assert intel.is_file() and not intel.is_symlink() and intel.stat().st_size==16916559 and sha(intel)==expected,'Intel source archive differs from reviewed bytes'
  import shutil;shutil.copyfile(intel,a.out/filename);assert sha(a.out/filename)==expected
  result['AdditionalAssets']=[{'ID':'ai-llama-mac-x64','Filename':filename,'URL':f'https://github.com/Bjornb2/CarryOnDrive/releases/download/{a.tag}/{filename}','Size':16916559,'SHA256':expected,'SourceURL':f'https://github.com/Bjornb2/CarryOnDrive/releases/download/{a.tag}/CarryOnDrive-ai-runtime-corresponding-source.tar.gz'}]
 a.definitions.parent.mkdir(parents=True,exist_ok=True);temp=a.definitions.with_suffix('.tmp');temp.write_text(json.dumps(result,indent=2)+'\n');os.replace(temp,a.definitions);(a.out/'runtime-downloads.json').write_text(json.dumps(result,indent=2)+'\n');(a.out/'SHA256SUMS').write_text(''.join(f"{r['SHA256']}  {r['Filename']}\n" for r in records+result.get('AdditionalAssets',[])))
 print('PASS five manifest-pinned runtime archives; no models, data or publication',flush=True)
if __name__=='__main__':main()
