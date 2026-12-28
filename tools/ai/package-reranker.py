import sys,os,shutil,json,hashlib,time
from pathlib import Path
from importlib.metadata import distribution
from packaging.requirements import Requirement
import argparse
parser=argparse.ArgumentParser(description="Package the native offline LangChain cross-encoder helper using an existing standalone Python and installed dependencies")
parser.add_argument('--runtime',required=True,type=Path)
parser.add_argument('--model',required=True,type=Path)
parser.add_argument('--output',required=True,type=Path)
args=parser.parse_args()
dest=args.output.resolve();dest.mkdir(parents=True,exist_ok=True)
src=args.runtime.resolve()
def ignore(path,names):
 return names if Path(path).name=='site-packages' else [n for n in names if n in ['__pycache__','.DS_Store']]
if not (dest/'python/bin/python3.12').exists():shutil.copytree(src,dest/'python',ignore=ignore,dirs_exist_ok=True)
deps=dest/'deps';deps.mkdir(exist_ok=True)
pending=['sentence-transformers','torch','langchain','langchain-community'];seen=set();versions={}
while pending:
 name=pending.pop();key=name.lower().replace('_','-')
 if key in seen:continue
 seen.add(key);dist=distribution(name);versions[dist.metadata['Name']]=dist.version
 for req in dist.requires or []:
  r=Requirement(req)
  if r.marker and not r.marker.evaluate({'extra':''}):continue
  pending.append(r.name)
 for file in dist.files or []:
  if str(file).startswith('../') or '__pycache__' in file.parts or str(file).endswith('.pyc'):continue
  src_file=Path(dist.locate_file(file));dst=deps/str(file)
  if src_file.is_file():dst.parent.mkdir(parents=True,exist_ok=True);shutil.copy2(src_file,dst)
print('Packaged',len(versions),'dependency distributions',flush=True)
model=args.model.resolve()
shutil.copytree(model,dest/'model',ignore=shutil.ignore_patterns('.cache'),dirs_exist_ok=True)
(dest/'versions.json').write_text(json.dumps(versions,indent=2))
print('Runtime bytes',sum(p.stat().st_size for p in dest.rglob('*') if p.is_file()),flush=True)
