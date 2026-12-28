from pathlib import Path
import json,concurrent.futures as cf,subprocess,hashlib,time,bisect
loc=Path("parts")
files=list(loc.glob("*.json"))
assert len(files)==13
source="https://build.protomaps.com/20261222.pmtiles"
spans=sorted((a,a+n) for p in files for a,n in json.loads(p.read_bytes()))
ranges=[]
for a,b in spans:
 if ranges and a-ranges[-1][1]<350000:ranges[-1][1]=max(b,ranges[-1][1])
 else:ranges.append([a,b])
def chunks(a,b):
 while a<b:
  n=min(16<<20,b-a)
  yield (a,a+n)
  a+=n
parts=[x for a,b in ranges for x in chunks(a,b)]
starts=[a for a,b in parts]
print(len(parts),sum(b-a for a,b in parts),flush=True)
def fetch(ab):
 a,b=ab;target=loc/f'x{a}';n=b-a
 if not target.exists() or target.stat().st_size!=n:
  subprocess.run(['curl','-fsSL','--retry','4','--retry-all-errors','--max-time','120','--max-filesize',str(n),'-r',f'{a}-{b-1}',source,'-o',str(target)],check=True)
 assert target.stat().st_size==n
def spansFor(p):
 for a,n in json.loads(p.read_bytes()):
  while n:
   i=bisect.bisect_right(starts,a)-1;start,end=parts[i];k=min(n,end-a);assert k>0
   yield start,a-start,k
   a+=k;n-=k
with cf.ThreadPoolExecutor(5) as pool:
 jobs={}
 for p in sorted(files,key=lambda p:sum(n for a,n in json.loads(p.read_bytes()))):
  for start,_,_ in spansFor(p):
   if start not in jobs:jobs[start]=pool.submit(fetch,parts[bisect.bisect_left(starts,start)])
 for p in sorted(files,key=lambda p:sum(n for a,n in json.loads(p.read_bytes()))):
  h=hashlib.sha256(p.with_suffix('.head').read_bytes())
  for start,offset,count in spansFor(p):
   jobs[start].result()
   with (loc/f'x{start}').open('rb') as f:f.seek(offset);h.update(f.read(count))
  p.with_suffix('.sha').write_text(h.hexdigest())
  print(p,h.hexdigest(),flush=True)
