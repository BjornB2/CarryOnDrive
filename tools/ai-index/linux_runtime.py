"""Read-only ELF dependency checks for the packaged CPU-only Ollama runtime."""
import struct
from pathlib import Path
SYSTEM_LIBRARIES={'libc.so.6','libm.so.6','libdl.so.2','librt.so.1','libpthread.so.0','libstdc++.so.6','libgcc_s.so.1','libresolv.so.2','ld-linux-x86-64.so.2','ld-linux-aarch64.so.1'}
def elf_dependencies(path):
 path=Path(path)
 if path.stat().st_size>64<<20:raise ValueError('CPU runtime ELF exceeds review limit')
 data=path.read_bytes()
 if data[:4]!=b'\x7fELF':return None
 if data[4:6]!=b'\x02\x01':raise ValueError('Unsupported ELF format')
 machine=struct.unpack_from('<H',data,18)[0];start=struct.unpack_from('<Q',data,32)[0];size,count=struct.unpack_from('<HH',data,54)
 if size!=56 or count>128:raise ValueError('Invalid ELF program headers')
 programs=[struct.unpack_from('<IIQQQQQQ',data,start+i*size) for i in range(count)];dynamic=next((x for x in programs if x[0]==2),None)
 if dynamic is None:return {'machine':machine,'needed':[],'rpath':[]}
 entries=[]
 for off in range(dynamic[2],dynamic[2]+dynamic[5],16):
  kind,value=struct.unpack_from('<QQ',data,off)
  if kind==0:break
  entries.append((kind,value))
 address=next((value for kind,value in entries if kind==5),None)
 if address is None:return {'machine':machine,'needed':[],'rpath':[]}
 load=next(x for x in programs if x[0]==1 and x[3]<=address<x[3]+x[5]);strings=load[2]+address-load[3]
 def text(index):return data[strings+index:data.index(b'\0',strings+index)].decode()
 return {'machine':machine,'needed':[text(v) for k,v in entries if k==1],'rpath':[text(v) for k,v in entries if k in (15,29)]}
def verify_linux_runtime(root,platform):
 if platform not in ('linux-amd64','linux-arm64'):raise ValueError('Not a supported Linux CPU target')
 root=Path(root);candidates=[root/'lib/ollama',root/'ollama/lib/ollama'];lib=next((p for p in candidates if p.is_dir()),candidates[0]);cpu='libggml-cpu-x64.so' if platform.endswith('amd64') else 'libggml-cpu-armv8.0_1.so'
 required=['llama-server','libllama-server-impl.so','libggml-base.so',cpu]
 for name in required:
  if not(lib/name).is_file():raise ValueError('Missing Linux CPU runtime: '+name)
 result=[];machine=62 if platform.endswith('amd64') else 183
 for file in sorted(lib.iterdir()):
  if file.is_symlink() or not file.is_file():raise ValueError('CPU runtime must contain regular files only')
  if any(s in file.name.lower() for s in ('cuda','vulkan','rocm')):raise ValueError('Unexpected GPU runtime in CPU bundle')
  item=elf_dependencies(file)
  if item is None:
   if file.name in required:raise ValueError('Required runner is not ELF: '+file.name)
   continue
  if item['machine']!=machine:raise ValueError('Wrong ELF target: '+file.name)
  bundled=[]
  for dependency in item['needed']:
   if (lib/dependency).is_file():bundled.append(dependency)
   elif dependency not in SYSTEM_LIBRARIES:raise ValueError('Unresolved Linux dependency: '+file.name+' -> '+dependency)
  if bundled and not any('$ORIGIN' in value for value in item['rpath']):raise ValueError('Missing local loader path: '+file.name)
  result.append({'file':file.name,**item})
 return result
