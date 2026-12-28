#!/usr/bin/env python3
"""Verify and archive the complete prepared runtime source dossier; never publish."""
import argparse,gzip,hashlib,json,pathlib,tarfile,os
REQUIRED=('SOURCE-DOWNLOADS.json','SOURCE-COVERAGE.json','BUILDING.md','COD-DISTRIBUTION-NOTICES.txt','runtime-archive-descriptors.json','node-source.tar.gz','napi-source.tar.gz','openzim-binding-source.tar.gz','libzim-source.tar.gz','vcpkg-source.tar.gz','ollama-source.tar.gz','sqlite-helper-build-info.json','napi-official-binary-correspondence.json','openzim-arm64-correspondence.json')
def sha(path):
 with path.open('rb') as f:return hashlib.file_digest(f,'sha256').hexdigest()
def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--inputs',type=pathlib.Path,required=True);p.add_argument('--out',type=pathlib.Path,required=True);a=p.parse_args()
 if a.out.exists():raise SystemExit('Existing output refused')
 root=a.inputs.resolve()
 for name in REQUIRED:
  if not (root/name).is_file() or (root/name).is_symlink():raise SystemExit('Missing reviewed source input: '+name)
 downloads=json.loads((root/'SOURCE-DOWNLOADS.json').read_text())
 for x in downloads['Files']:
  rel=pathlib.PurePosixPath(x['Path'])
  if rel.is_absolute() or '..' in rel.parts or '\\' in str(rel):raise SystemExit('Invalid source path')
  f=root.joinpath(*rel.parts)
  if f.is_symlink() or not f.is_file() or f.stat().st_size!=x['Size'] or sha(f)!=x['SHA256']:raise SystemExit('Source input differs from its reviewed bytes: '+str(rel))
 coverage=json.loads((root/'SOURCE-COVERAGE.json').read_text())
 if coverage.get('SourceInputsComplete') is not True:raise SystemExit('Source coverage remains incomplete')
 files=[]
 for f in sorted(root.rglob('*')):
  rel=f.relative_to(root)
  if any(x in {'.git','node_modules','__pycache__','out','build'} for x in rel.parts):continue
  if f.is_symlink():raise SystemExit('Source symlink requires review')
  if f.is_file() and rel.as_posix()!='SOURCE-FILES.json':files.append({'Path':rel.as_posix(),'Size':f.stat().st_size,'SHA256':sha(f)})
 (root/'SOURCE-FILES.json').write_text(json.dumps({'Version':1,'Files':files},indent=2)+'\n')
 files.append({'Path':'SOURCE-FILES.json','Size':(root/'SOURCE-FILES.json').stat().st_size,'SHA256':sha(root/'SOURCE-FILES.json')})
 a.out.parent.mkdir(parents=True,exist_ok=True)
 with a.out.open('xb') as raw,gzip.GzipFile(filename='',fileobj=raw,mode='wb',mtime=0,compresslevel=6) as gz,tarfile.open(fileobj=gz,mode='w|',format=tarfile.PAX_FORMAT) as tar:
  for item in files:
   f=root/item['Path'];info=tarfile.TarInfo('CarryOnDrive-ai-runtime-source/'+item['Path']);info.size=item['Size'];info.mtime=0;info.uid=info.gid=0;info.uname=info.gname='';info.mode=0o755 if f.name.endswith('.sh') else 0o644
   with f.open('rb') as stream:tar.addfile(info,stream)
 # Verify archived source bytes rather than only testing the gzip footer.
 with tarfile.open(a.out,'r:gz') as tar:
  members=tar.getmembers()
  if len(members)!=len(files):raise SystemExit('Source archive file count differs')
  for member,item in zip(members,files):
   if member.name!='CarryOnDrive-ai-runtime-source/'+item['Path']:raise SystemExit('Source archive path differs')
   if hashlib.file_digest(tar.extractfile(member),'sha256').hexdigest()!=item['SHA256']:raise SystemExit('Archived source differs: '+item['Path'])
 report={'Version':1,'Filename':a.out.name,'Size':a.out.stat().st_size,'SHA256':sha(a.out),'Files':len(files),'SourceInputsComplete':True,'ArchiveSourceHashesVerified':True,'Published':False,'NoModels':True}
 a.out.with_suffix(a.out.suffix+'.json').write_text(json.dumps(report,indent=2)+'\n');print(json.dumps(report),flush=True)
if __name__=='__main__':main()
