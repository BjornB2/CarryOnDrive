"""Generate download plans from reviewed uv Python 3.12 lock files and python-build-standalone releases metadata."""
import json,tomllib,pathlib,urllib.parse,hashlib,subprocess,concurrent.futures
from pip._vendor.packaging.tags import cpython_tags, compatible_tags, mac_platforms
from pip._vendor.packaging.utils import parse_wheel_filename
root=pathlib.Path("out/m7/cli-lock")
plans={}
for file in root.glob("pylock.*.toml"):
 platform=file.name[7:-5]
 arch=platform.split("-")[0]
 arm=arch=="aarch64"
 if 'apple' in platform:tags=list(mac_platforms((14,0),'arm64' if arm else 'x86_64'));os='macos'
 elif 'windows' in platform:tags=['win_arm64' if arm else 'win_amd64'];os='windows'
 else:tags=[f'manylinux_2_{n}_{arch}' for n in range(28,16,-1)]+['manylinux2014_'+arch];os='linux'
 usable=list(cpython_tags((3,12),abis=['cp312'],platforms=tags))+list(compatible_tags((3,12),'cp312',platforms=tags))
 rt=next(a for a in json.load(open(root.parent/'python.json'))['assets'] if a['name'].startswith('cpython-3.12.') and a['name'].endswith('-'+platform+'-install_only_stripped.tar.gz'))
 plan=[dict(URL=rt['browser_download_url'],Size=rt['size'],Digest=rt['digest'][7:])]
 for pkg in tomllib.loads(file.read_text())['packages']:
  candidates=[]
  for w in pkg.get('wheels',[]):
   tags=parse_wheel_filename(urllib.parse.unquote(w['url'].split('/')[-1]))[-1]
   matches=[i for i,t in enumerate(usable) if t in tags]
   if matches:candidates.append((min(matches),w))
  if not candidates and pkg['name']!='pyqrcode':print(platform,pkg['name'],'not available');break
  source=min(candidates,key=lambda x:x[0])[1] if candidates else pkg['sdist']
  plan.append(dict(URL=source['url'],Size=source['size'],Digest=source['hashes']['sha256']))
 else:plans['radio-cli-'+os+('-arm64' if arm else '-x64')]=plan
pathlib.Path('internal/library/radio-cli.json').write_text(json.dumps(plans,indent=2,sort_keys=True)+'\n')
def download(a):
 target=root/a['Digest']
 if not target.exists():subprocess.run(['curl','-fsSL','--retry','2',a['URL'],'-o',str(target)],check=True)
 assert hashlib.sha256(target.read_bytes()).hexdigest()==a['Digest']
print(list(plans),flush=True)
with concurrent.futures.ThreadPoolExecutor(5) as pool:list(pool.map(download,{a['Digest']:a for plan in plans.values() for a in plan}.values()))
