"""Resolve reviewed Piper platform locks to exact downloadable wheels (no execution)."""
import json,tomllib,pathlib,urllib.parse,hashlib,urllib.request
from pip._vendor.packaging.tags import cpython_tags,compatible_tags,mac_platforms
from pip._vendor.packaging.utils import parse_wheel_filename
root=pathlib.Path(__file__).resolve().parents[2];lockroot=pathlib.Path(__file__).resolve().parent;out={'Platforms':{},'Piper':[]}
rt=json.loads((root/'internal/library/radio-cli.json').read_text())
labels={'x86_64-pc-windows-msvc':('Windows x64','windows-x64'),'aarch64-apple-darwin':('macOS Apple Silicon','macos-arm64'),'x86_64-apple-darwin':('macOS Intel','macos-x64'),'x86_64-unknown-linux-gnu':('Linux x64','linux-x64'),'aarch64-unknown-linux-gnu':('Linux ARM64','linux-arm64')}
for lock in lockroot.glob('pylock.*.toml'):
 target=lock.name[7:-5];label,key=labels[target];arm=target.startswith('aarch64');arch='aarch64' if arm else 'x86_64'
 if 'apple' in target:plats=list(mac_platforms((14,0),'arm64' if arm else 'x86_64'))
 elif 'windows' in target:plats=['win_amd64']
 else:plats=[f'manylinux_2_{n}_{arch}' for n in range(35,16,-1)]+['manylinux2014_'+arch]
 tags=list(cpython_tags((3,12),abis=['cp312'],platforms=plats))+list(compatible_tags((3,12),'cp312',platforms=plats))
 runtime=rt['radio-cli-'+key][0]
 files=[dict(Name=urllib.parse.unquote(runtime['URL'].split('/')[-1]),URL=runtime['URL'],Size=runtime['Size'],SHA256=runtime['Digest'],Role='dependency')]
 version=''
 for pkg in tomllib.loads(lock.read_text())['packages']:
  candidates=[]
  for w in pkg.get('wheels',[]):
   name=urllib.parse.unquote(w['url'].split('/')[-1]);wtags=parse_wheel_filename(name)[-1];matches=[i for i,t in enumerate(tags) if t in wtags]
   if matches:candidates.append((min(matches),w,name))
  if not candidates:raise RuntimeError((target,pkg['name'],'no matching wheel'))
  _,w,name=min(candidates,key=lambda x:x[0]);files.append(dict(Name=name,URL=w['url'],Size=w['size'],SHA256=w['hashes']['sha256'],Role='dependency'))
  if pkg['name']=='piper-tts':version=pkg['version']
 variant=dict(ID=hashlib.sha256(('piper\0'+target).encode()).hexdigest(),Title='Python 3.12 · Piper '+version,Platform=label,Compute='CPU',Status='complete',Integrity='source-sha256',Revision=version,Files=files,Size=sum(f['Size'] for f in files),Engines=['Piper'])
 out['Piper'].append(variant)
# Preserve approved dependencies when updating Piper metadata.
old=json.loads((root/'internal/aicatalog/engine-dependencies.json').read_text());out['Platforms']=old.get('Platforms',{})
for v in out['Piper']:
 if v['Platform'].startswith('Windows'):
  v['Files'] += out['Platforms'].get(v['Platform'],[])
  v['Size']=sum(f['Size'] for f in v['Files'])
(root/'internal/aicatalog/engine-dependencies.json').write_text(json.dumps(out,indent=2)+'\n')
print([(v['Platform'],v['Revision'],len(v['Files'])) for v in out['Piper']])
