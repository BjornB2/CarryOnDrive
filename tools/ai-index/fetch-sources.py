#!/usr/bin/env python3
"""Rehydrate reviewed upstream source inputs with exact hashes; no runtime or model download."""
import argparse,hashlib,json,pathlib,urllib.request

def main():
 p=argparse.ArgumentParser(description=__doc__);p.add_argument('--inventory',type=pathlib.Path,required=True);p.add_argument('--out',type=pathlib.Path,required=True);a=p.parse_args()
 if a.out.exists():raise SystemExit('Existing output refused')
 data=json.loads(a.inventory.read_text());a.out.mkdir(parents=True)
 for x in data['Files']:
  rel=pathlib.PurePosixPath(x['Path']);url=x.get('URL')
  if not url:continue
  if rel.is_absolute() or '..' in rel.parts or '\\' in str(rel) or not url.startswith('https://'):raise SystemExit('Unreviewed source location')
  f=a.out.joinpath(*rel.parts);f.parent.mkdir(parents=True,exist_ok=True);h=hashlib.sha256();count=0
  with urllib.request.urlopen(urllib.request.Request(url,headers={'User-Agent':'CarryOnDrive-source-reproduction'}),timeout=90) as response,f.open('xb') as out:
   while block:=response.read(1024*1024):
    count+=len(block)
    if count>x['Size']:raise SystemExit('Source exceeds reviewed size: '+str(rel))
    h.update(block);out.write(block)
  if count!=x['Size'] or h.hexdigest()!=x['SHA256']:raise SystemExit('Source integrity failed: '+str(rel))
 print('Reviewed upstream source inputs reproduced; copy the local project glue and supplied build recipes from the source release. Nothing published.')
if __name__=='__main__':main()
