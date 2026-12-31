#!/usr/bin/env python3
"""Collect exact text-only notices from verified embedded E5 runtime archives."""
import argparse,hashlib,json,pathlib,stat,zipfile
TARGETS=('darwin-arm64','darwin-amd64','windows-amd64','linux-amd64','linux-arm64')
def sha(raw):return hashlib.sha256(raw).hexdigest()
def collect(source,out):
 if out.exists():raise ValueError('Output already exists; review it instead of overwriting')
 descriptors={d['ID']:d for file in ['e5-base-downloads.json','ai-e5-downloads.json'] for d in json.loads((source/'internal/library'/file).read_text())['Packages']}
 selected=[]
 for target in TARGETS:
  for family,ident in [('indexer','ai-e5-base-'),('e5','ai-e5-runtime-')]:
   d=descriptors[ident+target];archive=source/'internal/library/bundled-ai'/target/(family+'.zip')
   if archive.is_symlink()or not archive.is_file():raise ValueError('Missing regular staged archive: '+target+'/'+family)
   raw=archive.read_bytes()
   if len(raw)!=d['Size']or sha(raw)!=d['SHA256']:raise ValueError('Archive pin differs: '+target+'/'+family)
   with zipfile.ZipFile(archive)as z:
    manifest=z.read('runtime-manifest.json')
    if sha(manifest)!=d['ManifestSHA256']:raise ValueError('Manifest pin differs')
    pins={f['Path']:(f['Size'],f['SHA256'])for f in json.loads(manifest)['Files']};pins['COD-DISTRIBUTION-NOTICES.txt']=(d['NoticeSize'],d['NoticeSHA256'])
    found=0
    for info in z.infolist():
     n=info.filename;name=pathlib.PurePosixPath(n)
     if n!='COD-DISTRIBUTION-NOTICES.txt'and not(n.startswith(('licenses/','node/','node_modules/'))and any(k in name.name.lower()for k in ['license','notice','copyright','patent','copying'])):continue
     if n.endswith('.json'):continue
     if name.is_absolute()or'..'in name.parts or'\\'in n or':'in n or not stat.S_ISREG(info.external_attr>>16):raise ValueError('Unsafe notice entry')
     text=z.read(info)
     if len(text)>8*1024*1024 or pins.get(n)!=(len(text),sha(text)):raise ValueError('Notice identity differs')
     text.decode('utf-8');selected.append((pathlib.Path(target)/family/pathlib.Path(*name.parts),text,{'target':target,'family':family,'archiveSHA256':d['SHA256'],'path':n,'bytes':len(text),'sha256':sha(text)}));found+=1
    if found<2:raise ValueError('Missing native notices')
 out.mkdir(parents=True)
 for relative,text,_ in selected:
  p=out/relative;p.parent.mkdir(parents=True,exist_ok=True);p.write_bytes(text)
 report={'schemaVersion':1,'kind':'verified text-only embedded runtime notice dossier','files':[r for _,_,r in selected],'modelOrBinaryPayloadIncluded':False}
 (out/'inventory.json').write_text(json.dumps(report,indent=2)+'\n');return report
if __name__=='__main__':
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--source',required=True,type=pathlib.Path);p.add_argument('--out',required=True,type=pathlib.Path);a=p.parse_args();r=collect(a.source,a.out);print('PASS verified text-only bundled AI notices:',len(r['files']),'texts; no binary/model payload')
