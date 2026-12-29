#!/usr/bin/env python3
"""Metadata-only PMTiles extract plans; never requests tile payload bytes."""
import argparse,base64,bisect,gzip,hashlib,json,math,os,struct,subprocess,sys,time
from pathlib import Path
sys.path.insert(0,str(Path(__file__).parent/'deps'))
from shapely.geometry import shape,box,Point
from shapely.ops import transform
from shapely.prepared import prep
SOURCE=Path(__file__).resolve().parent
BASE=SOURCE.parents[2]
WORK=Path(os.environ.get('COD_EXTRACT_WORK','/private/tmp/cod-map-stable-20260811'))
WORK.mkdir(parents=True,exist_ok=True)
CACHE=WORK/'cache'; CACHE.mkdir(exist_ok=True)
URL='https://build.protomaps.com/20260811.pmtiles'
ETAG='"e4343a15fa4bf60f81112ba7784a3f73-512"'
SIZE=137295889397
FETCHED=0

def fetch(a,n):
 global FETCHED
 # Hard prohibition: actual tile bytes occupy [16384,136944963595).
 assert n>0 and n<16*1024*1024 and (a+n<=16384 or a>=136944963595),(a,n)
 key=f'dir{a}-{a+n-1}'
 for folder in (CACHE,):
  p=folder/key
  if p.exists() and p.stat().st_size==n:return p.read_bytes()
 p=CACHE/key; hdr=CACHE/(key+'.headers');tmp=CACHE/(key+'.tmp')
 subprocess.run(['curl','-fsS','--retry','4','--retry-delay','1','--max-time','90','--max-filesize',str(n),'-H','If-Match: '+ETAG,'-H','Accept-Encoding: identity','-r',f'{a}-{a+n-1}','-D',str(hdr),URL,'-o',str(tmp)],check=True)
 headers=hdr.read_text().lower();assert any(line.startswith(('http/2 206','http/1.1 206')) for line in headers.splitlines()) and 'etag: '+ETAG.lower() in headers,headers
 assert f'content-range: bytes {a}-{a+n-1}/{SIZE}' in headers,headers
 data=tmp.read_bytes();assert len(data)==n;tmp.rename(p);FETCHED+=n;return data

def varints(data):
 out=[];v=s=0
 for c in data:
  v|=(c&127)<<s
  if c<128:out.append(v);v=s=0
  else:s+=7;assert s<64
 assert s==0
 return out

def decode(data):
 v=varints(gzip.decompress(data));n=v[0];assert len(v)==1+4*n
 ids=[];s=0
 for d in v[1:1+n]:s+=d;ids.append(s)
 runs=v[1+n:1+2*n];lens=v[1+2*n:1+3*n];offs=v[1+3*n:];last=0;out=[]
 for i in range(n):
  off=offs[i]-1 if offs[i] else last
  out.append((ids[i],off,lens[i],runs[i]));last=off+lens[i]
 return out

def uv(n):
 b=bytearray()
 while n>=128:b.append((n&127)|128);n>>=7
 b.append(n);return b

def encode(rows):
 data=bytearray(uv(len(rows)));prev=0
 for tid,off,n,run in rows:data+=uv(tid-prev);prev=tid
 for r in rows:data+=uv(r[3])
 for r in rows:data+=uv(r[2])
 prev=0
 for i,r in enumerate(rows):data+=uv(0 if i and r[1]==prev else r[1]+1);prev=r[1]+r[2]
 return gzip.compress(bytes(data),mtime=0)

def directories(rows):
 root=encode(rows)
 if len(root)<=16384-127:return root,b''
 chunk=4096
 while True:
  leaves=bytearray();rootrows=[]
  for i in range(0,len(rows),chunk):
   b=encode(rows[i:i+chunk]);rootrows.append((rows[i][0],len(leaves),len(b),0));leaves+=b
  root=encode(rootrows)
  if len(root)<=16384-127:return root,bytes(leaves)
  chunk*=2

def hilbert(z,x,y):
 d=0;s=1<<(z-1) if z else 0
 while s:
  rx=bool(x&s);ry=bool(y&s);d+=s*s*((3*rx)^ry)
  if not ry:
   if rx:x=(1<<z)-1-x;y=(1<<z)-1-y
   x,y=y,x
  s>>=1
 return d

def level(z):return ((1<<(2*z))-1)//3

def projected(x,y,z=None):
 # shapely transform supports coordinate arrays and individual coordinates.
 try:return [((v+180)/360) for v in x],[(1-math.asinh(math.tan(math.radians(max(-85.05112878,min(85.05112878,v)))))/math.pi)/2 for v in y]
 except TypeError:return (x+180)/360,(1-math.asinh(math.tan(math.radians(max(-85.05112878,min(85.05112878,y)))))/math.pi)/2

def intervals(geometry,maxzoom):
 g=transform(projected,geometry);p=prep(g);out=[]
 def walk(z,x,y):
  n=1<<z;r=box(x/n,y/n,(x+1)/n,(y+1)/n)
  if not p.intersects(r):return
  h=hilbert(z,x,y)
  if z==maxzoom or p.contains(r):
   for target in range(z,maxzoom+1):
    length=1<<(2*(target-z));start=level(target)+h*length;out.append((start,start+length))
  else:
   out.append((level(z)+h,level(z)+h+1))
   for dx,dy in ((0,0),(0,1),(1,0),(1,1)):walk(z+1,x*2+dx,y*2+dy)
 walk(0,0,0);out.sort();merged=[]
 for a,b in out:
  if merged and a<=merged[-1][1]:merged[-1]=(merged[-1][0],max(b,merged[-1][1]))
  else:merged.append((a,b))
 return merged

def trim(rows,iv):
 starts=[a for a,b in iv];out=[];leaves=[]
 for i,(tid,off,n,run) in enumerate(rows):
  end=tid+run if run else (rows[i+1][0] if i+1<len(rows) else level(16))
  j=max(0,bisect.bisect_right(starts,tid)-1)
  while j<len(iv) and iv[j][0]<end:
   a,b=iv[j];lo=max(a,tid);hi=min(b,end)
   if lo<hi:
    if not run:leaves.append((tid,off,n,0));break
    out.append((lo,off,n,hi-lo))
   j+=1
 return out,leaves

def reencode(rows):
 seen={};new=[];ranges=[];size=0
 for tid,off,n,run in sorted(rows):
  if (off,n) not in seen:
   seen[off,n]=size
   if ranges and ranges[-1][0]+ranges[-1][1]==off:ranges[-1][1]+=n
   else:ranges.append([off,n])
   size+=n
  new.append((tid,seen[off,n],n,run))
 return new,ranges,size,len(seen)

def build(country,geom,z,source):
 h,fields,root,metadata=source
 iv=intervals(geom,z);rows,leaves=trim(root,iv)
 for _,off,n,_ in leaves:
  extra,nested=trim(decode(fetch(fields[4]+off,n)),iv);assert not nested;rows.extend(extra)
 rows.sort();assert rows and all(rows[i][0]+rows[i][3]<=rows[i+1][0] for i in range(len(rows)-1))
 new,ranges,tilebytes,contents=reencode(rows);newroot,newleaves=directories(new)
 prefix=bytearray(h);offset=127+len(newroot)+len(metadata)+len(newleaves)
 nf=[127,len(newroot),127+len(newroot),len(metadata),127+len(newroot)+len(metadata),len(newleaves),offset,tilebytes,sum(r[3] for r in new),len(new),contents]
 struct.pack_into('<11Q',prefix,8,*nf);prefix[96]=1;prefix[97]=2;prefix[100]=0;prefix[101]=z
 bounds=[round(v,7) for v in geom.bounds];struct.pack_into('<4i',prefix,102,*[round(v*1e7) for v in bounds]);prefix[118]=min(prefix[118],z)
 struct.pack_into('<2i',prefix,119,round((bounds[0]+bounds[2])/2*1e7),round((bounds[1]+bounds[3])/2*1e7))
 prefix+=newroot+metadata+newleaves
 assert len(prefix)==offset
 ranges=[[fields[6]+a,n] for a,n in ranges]
 plan=dict(Schema=1,SourceURL=URL,SourceETag=ETAG,SourceSize=SIZE,SourceHeaderSHA256=hashlib.sha256(h).hexdigest(),MaxZoom=z,Head=base64.b64encode(prefix).decode(),Ranges=ranges,OutputSize=len(prefix)+tilebytes,Country=country,Bounds=bounds)
 raw=json.dumps(plan,separators=(',',':'),ensure_ascii=False).encode();identity=hashlib.sha256(raw).hexdigest()
 return identity,raw,plan

def countries():
 codes=json.loads((SOURCE/'country-codes.json').read_text());assert len(codes)==39 and len(set(codes))==39
 codes += ['NLD','BEL','DEU']
 features=json.loads((SOURCE/'countries.geojson').read_text())['features'];out={}
 for code in codes:
  f=next((x for x in features if x['properties']['ADM0_A3']==('KOS' if code=='XKX' else code)),None)
  assert f is not None,code
  geom=shape(f['geometry'])
  if code=='CYP':geom=geom.union(shape(next(x['geometry'] for x in features if x['properties']['ADM0_A3']=='CYN')))
  if code=='UKR':
   russian=shape(next(x['geometry'] for x in features if x['properties']['ADM0_A3']=='RUS'))
   crimea=next(part for part in russian.geoms if part.covers(Point(34.1,44.95)))
   geom=geom.union(crimea)
  # Retain only European mainland/islands, never overseas France/Portugal/etc.
  geom=geom.intersection(box(-32,27,65,84))
  if code=='RUS':geom=geom.intersection(box(30,50,50,58).union(box(27,58,45,70))) # existing European NW coverage
  if code=='TUR':geom=geom.intersection(box(26,40.7,30.2,42.2)) # European side and existing nearby coverage
  assert not geom.is_empty,code
  geom=geom.buffer(.02).intersection(box(-180,-85,180,85))
  out[code]=(geom,f['properties'])
 out['WLD']=(box(-180,-85,180,85),dict(NAME_NL='Wereld',NAME_EN='World'))
 return out

def main():
 # This retained superseded patch is explicit: never silently switch to rolling daily builds.
 assert URL=='https://build.protomaps.com/20260811.pmtiles' and SIZE==137295889397
 assert '20260811' in str(WORK), 'Use a source-isolated metadata cache'
 ap=argparse.ArgumentParser();ap.add_argument('--country',action='append');ap.add_argument('--output',type=Path,default=WORK/'mapdata');args=ap.parse_args()
 h=fetch(0,127);assert h[:8]==b'PMTiles\x03';fields=struct.unpack_from('<11Q',h,8);assert fields[6]==16384 and fields[6]+fields[7]==136944963595
 source=(h,fields,decode(fetch(fields[0],fields[1])),fetch(fields[2],fields[3]));out=args.output; (out/'extracts').mkdir(parents=True,exist_ok=True)
 records=[]
 if args.country and (out/'stable-catalog.json').exists():records=[r for r in json.loads((out/'stable-catalog.json').read_text()) if r['Country'] not in args.country]
 for country,(geom,props) in countries().items():
  if args.country and country not in args.country:continue
  for z,purpose in (((6,'world'),) if country=='WLD' else ((12,'compact'),(14,'standard'),(15,'full'))):
   identity,raw,plan=build(country,geom,z,source);(out/'extracts'/f'{identity}.json.gz').write_bytes(gzip.compress(raw,mtime=0))
   row=dict(ID=('map-world6' if country=='WLD' else f'map-{country.lower()}{z}' if country in ('NLD','BEL','DEU') else f'map-eu-{country.lower()}-extract-{z}'),Kind='map',Category='maps',Publisher='Protomaps',Version='20260811',Language='mul',License='OpenStreetMap · ODbL 1.0',URL=URL,NL=props['NAME_NL'],EN=props['NAME_EN'],Country=country,Size=plan['OutputSize'],Digest='',ExtractID=identity,Purpose=purpose,DescriptionNL=f'Offline kaart tot zoom {z}',DescriptionEN=f'Offline map to zoom {z}')
   if country=='RUS':row['NL']='Europees Rusland · centraal en noordwest';row['EN']='European Russia · central and northwest'
   if country=='TUR':row['NL']='Turkije · Europees deel';row['EN']='Turkey · European part'
   records.append(row);print(country,z,plan['OutputSize'],len(plan['Ranges']),identity,flush=True)
  records.sort(key=lambda r:(r['Country'],['compact','standard','full','world'].index(r['Purpose'])))
  (out/'stable-catalog.json').write_text(json.dumps(records,ensure_ascii=False,indent=2)+'\n')
 (WORK/'generation-status.json').write_text(json.dumps(dict(plans=len(records),source_header_sha256=hashlib.sha256(h).hexdigest(),network_metadata_bytes=FETCHED),indent=2))
if __name__=='__main__':main()
