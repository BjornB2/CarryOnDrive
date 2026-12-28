"""Compare the installed firmware assets to pinned flasher target lists."""
from pathlib import Path
import hashlib,io,json,re,sys,zipfile
root=Path(sys.argv[1])/'LoRa'
manifest=zipfile.ZipFile('cmd/launcher/pack-index.zip')
mt,mc=json.loads(manifest.read('packs.json'))
table=['# M7 · Firmware op TEST','','Per uitgave staat hoeveel passende bestanden of doelen zijn gevonden. Een overeenkomst is geen fysieke test.','','## Meshtastic','','| Apparaat | Target | '+' | '.join(mt['versions']['firmware'])+' |','|---|---|---|---|']
targets={}
for pack in [mt,mc]:
 for item in pack['files']:
  f=root/item['tag']/item['url'].split('/')[-1]
  assert f.stat().st_size==item['size'] and 'sha256:'+hashlib.sha256(f.read_bytes()).hexdigest()==item['digest'], f
  if pack==mt:
   z=zipfile.ZipFile(f)
   targets.setdefault(item['tag'],set()).update(json.loads(z.read(n))['platformioTarget'] for n in z.namelist() if n.endswith('.mt.json'))
   version=item['tag'].removeprefix('v')
   for path in z.namelist():
    name=Path(path).name
    if name.startswith('firmware-') and '-'+version in name and name.endswith(('.bin','.uf2','.hex','.zip')):
     targets[item['tag']].add(name[9:].split('-'+version)[0])
hw=json.loads(manifest.read('0/localapi/resource/deviceHardware'))
for d in hw:
 target=d.get('platformioTarget','')
 table.append('| '+d.get('displayName','?')+' | '+target+' | '+' | '.join('gevonden' if target in targets[tag] else '—' for tag in mt['versions']['firmware'])+' |')
print('Meshtastic',len(hw),[(k,len(v)) for k,v in targets.items()])
raw=zipfile.ZipFile(root/'meshcore-webflasher.zip').read('source.zip')
assert 'sha256:'+hashlib.sha256(raw).hexdigest()==next(a['digest'] for a in mc['web'] if a['name']=='source.zip')
z=zipfile.ZipFile(io.BytesIO(raw))
devices=json.loads(z.read(next(n for n in z.namelist() if n.endswith('/config.json') and n.count('/')==1)))['device']
table+=['','## MeshCore','','| Apparaat | Chip | Nieuwste per rol | Vorige per rol |','|---|---|---|---|']
for d in devices:
 counts=[]
 for idx in range(2):
  hits=set()
  for a in d['firmware']:
   g=a.get('github')
   if not g or g['type'] not in mc['versions']:continue
   tag=mc['versions'][g['type']][idx]
   for f in mc['files']:
    if f['tag']==tag and any(re.search(pat,f['url'].split('/')[-1]) for pat in g['files'].values()):hits.add(f['url'])
  counts.append(str(len(hits)))
 table.append('| '+d['name']+' | '+d['type']+' | '+' | '.join(counts)+' |')
print('MeshCore',len(devices),len(mc['files']))
Path('M7-RADIO.md').write_text('\n'.join(table)+'\n')
