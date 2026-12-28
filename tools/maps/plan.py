import os,json,threading,http.server,re,subprocess,struct,hashlib
from pathlib import Path
src="https://build.protomaps.com/20261222.pmtiles"
root=Path('parts');root.mkdir(exist_ok=True)
class Local(http.server.BaseHTTPRequestHandler):
 protocol_version='HTTP/1.1'
 def log_message(self,*a):pass
 def do_GET(self):
  a,b=map(int,re.fullmatch(r'bytes=(\d+)-(\d+)',self.headers['Range']).groups())
  n=b-a+1
  if 16384<=a<140166545322:
   spans.append((a,n));assert n>=8;data=struct.pack("<Q",a)+bytes(min(n,256*1024)-8)
  else:
   f=root/f'dir{a}-{b}'
   if not f.exists() or f.stat().st_size!=n:
    subprocess.run(['curl','-fsSL','--retry','3','--max-time','90','--max-filesize',str(n),'-r',f'{a}-{b}',src,'-o',str(f)],check=True)
   data=f.read_bytes();assert len(data)==n
  self.send_response(206);self.send_header('Content-Range',f'bytes {a}-{b}/140521408980');self.send_header('Content-Length',str(n));self.end_headers()
  while n>0:
   self.wfile.write(data[:n]);n-=len(data)
srv=http.server.ThreadingHTTPServer(('127.0.0.1',0),Local)
threading.Thread(target=srv.serve_forever,daemon=True).start()
for name,region in [('world',[]),('border',['--bbox=5.5,50.7,6.15,51.05'])]+[(k,['--region='+k+'.json']) for k in ['NLD','BEL','DEU']]:
 for z in ([6] if name=='world' else [12,14,15]):
  key=name.lower()+str(z)
  if (root/(key+'.json')).exists():continue
  spans=[]
  subprocess.run(['./pmtiles','extract','http://127.0.0.1:'+str(srv.server_port)+'/planet.pmtiles','empty.pmtiles','--maxzoom='+str(z),'--overfetch=0','--download-threads=1','-q']+region,check=True)
  with open('empty.pmtiles','rb') as f:
   h=f.read(127);start,size=struct.unpack_from('<QQ',h,56);f.seek(0)
   prefix=f.read(start)
   lengths=dict(spans);ordered=[]
   while len(ordered)<len(spans):
    off=struct.unpack('<Q',f.read(8))[0];length=lengths.pop(off)
    ordered.append((off,length));f.seek(length-8,1)
   spans=ordered
  assert sum(n for a,n in spans)==size,(spans[:5],size)
  (root/(key+'.head')).write_bytes(prefix)
  (root/(key+'.json')).write_text(json.dumps(spans))
  print(key,size,len(spans),flush=True)
