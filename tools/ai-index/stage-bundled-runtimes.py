#!/usr/bin/env python3
"""Build/stage verified E5-only prerequisites for -tags cod_bundled_ai.

No network or model payload. Removes Ollama/MLX/chat binaries from the frozen
legacy runtime ZIP, retaining exact Node/libzim/extractor/helper/legal bytes.
Legacy manifests and installed directories are never modified. --pin records
independent E5-base archive descriptors; ordinary builds verify those pins.
"""
import argparse, hashlib, json, os, pathlib, shutil, tempfile, zipfile
ROOT=pathlib.Path(__file__).resolve().parents[2]
TARGETS=('darwin-arm64','darwin-amd64','windows-amd64','linux-amd64','linux-arm64')
def sha(file):
 with file.open('rb') as stream:return hashlib.file_digest(stream,'sha256').hexdigest()
def digest(raw):return hashlib.sha256(raw).hexdigest()
def main():
 p=argparse.ArgumentParser(description=__doc__)
 p.add_argument('--runtime-dir',required=True,type=pathlib.Path);p.add_argument('--e5-dir',required=True,type=pathlib.Path)
 p.add_argument('--pin',action='store_true');args=p.parse_args()
 base=json.loads((ROOT/'internal/library/ai-runtime-downloads.json').read_text());e5=json.loads((ROOT/'internal/library/ai-e5-downloads.json').read_text())
 desc={d['ID']:d for d in base['Packages']+e5['Packages']};report=[];new=[]
 for target in TARGETS:
  dest=ROOT/'internal/library/bundled-ai'/target;dest.mkdir(parents=True,exist_ok=True)
  d=desc['ai-indexer-'+target];src=args.runtime_dir/d['Filename']
  assert src.is_file()and not src.is_symlink()and src.stat().st_size==d['Size']and sha(src)==d['SHA256'],'Legacy runtime digest mismatch'
  entries=[]
  with zipfile.ZipFile(src)as z:
   old=z.read('runtime-manifest.json');assert digest(old)==d['ManifestSHA256']
   pins={r['Path']:r for r in json.loads(old)['Files']}
   for info in z.infolist():
    n=info.filename
    if info.is_dir()or n.startswith(('ollama/','lib/ollama/'))or n=='runtime-manifest.json':continue
    raw=z.read(info)
    if n=='COD-DISTRIBUTION-NOTICES.txt':assert digest(raw)==d['NoticeSHA256']
    else:assert n in pins and len(raw)==pins[n]['Size']and digest(raw)==pins[n]['SHA256']
    assert not n.endswith(('.gguf','.safetensors','.onnx')),'Model payload forbidden'
    entries.append((info,raw))
  files=[{'Path':i.filename,'Size':len(raw),'SHA256':digest(raw)}for i,raw in entries if i.filename!='COD-DISTRIBUTION-NOTICES.txt']
  manifest=(json.dumps({'Version':1,'Files':sorted(files,key=lambda r:r['Path'])},indent=2)+'\n').encode()
  out=dest/'indexer.zip';fd,temp=tempfile.mkstemp(prefix='.runtime-',dir=dest);os.close(fd)
  try:
   with zipfile.ZipFile(temp,'w',compression=zipfile.ZIP_DEFLATED,compresslevel=9)as z:
    for i,raw in entries:z.writestr(i,raw)
    info=zipfile.ZipInfo('runtime-manifest.json',(2026,1,1,0,0,0));info.external_attr=0o100644<<16;info.compress_type=zipfile.ZIP_DEFLATED;z.writestr(info,manifest)
   os.replace(temp,out)
  finally:
   if os.path.exists(temp):os.unlink(temp)
  notice=next(raw for i,raw in entries if i.filename=='COD-DISTRIBUTION-NOTICES.txt')
  new.append({'ID':'ai-e5-base-'+target,'Target':target,'Filename':'indexer.zip','SourceURL':d['SourceURL'],'Size':out.stat().st_size,'SHA256':sha(out),'ManifestSHA256':digest(manifest),'UnpackedSize':sum(len(raw)for _,raw in entries)+len(manifest),'FileCount':len(entries)+1,'NoticeSize':len(notice),'NoticeSHA256':digest(notice)})
  d=desc['ai-e5-runtime-'+target];src=args.e5_dir/d['Filename'];assert src.is_file()and not src.is_symlink()and src.stat().st_size==d['Size']and sha(src)==d['SHA256'],'E5 runtime digest mismatch'
  out=dest/'e5.zip'
  if not out.exists()or sha(out)!=d['SHA256']:shutil.copyfile(src,out)
  report.append({'target':target,'baseBytes':new[-1]['Size'],'legacyBytes':desc['ai-indexer-'+target]['Size'],'e5Bytes':d['Size']})
 metadata={'Version':1,'Packages':new};pin=ROOT/'internal/library/e5-base-downloads.json'
 if args.pin:pin.write_text(json.dumps(metadata,indent=2)+'\n')
 else:assert json.loads(pin.read_text())==metadata,'E5 base pins changed; review before --pin'
 print(json.dumps({'result':'PASS','modelEmbedded':False,'legacyPinsUnchanged':True,'buildTags':['cod_bundled_ai'],'runtimeArchives':report},indent=2))
if __name__=='__main__':main()
