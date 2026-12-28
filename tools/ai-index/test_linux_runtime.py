import struct,tempfile,unittest
from pathlib import Path
from linux_runtime import elf_dependencies,verify_linux_runtime

def fixture(machine=62,needed=()):
 b=bytearray(1024);b[:6]=b'\x7fELF\x02\x01';struct.pack_into('<H',b,18,machine);struct.pack_into('<Q',b,32,64);struct.pack_into('<HH',b,54,56,2)
 struct.pack_into('<IIQQQQQQ',b,64,1,5,0,0,0,len(b),len(b),4096)
 strings=bytearray(b'\0$ORIGIN\0');offsets=[]
 for name in needed:offsets.append(len(strings));strings+=name.encode()+b'\0'
 entries=[(5,512),(10,len(strings)),(29,1)]+[(1,o) for o in offsets]+[(0,0)]
 struct.pack_into('<IIQQQQQQ',b,120,2,6,256,256,0,16*len(entries),16*len(entries),8)
 for i,e in enumerate(entries):struct.pack_into('<QQ',b,256+i*16,*e)
 b[512:512+len(strings)]=strings;return b
class ClosureTests(unittest.TestCase):
 def test_dynamic_dependencies_and_target(self):
  with tempfile.TemporaryDirectory() as d:
   p=Path(d)/'fixture';p.write_bytes(fixture(183,['libggml-base.so','libc.so.6']))
   self.assertEqual(elf_dependencies(p),{'machine':183,'needed':['libggml-base.so','libc.so.6'],'rpath':['$ORIGIN']})
 def test_incomplete_and_wrong_runtime_rejected(self):
  with tempfile.TemporaryDirectory() as d:
   lib=Path(d)/'ollama/lib/ollama';lib.mkdir(parents=True)
   with self.assertRaisesRegex(ValueError,'Missing Linux CPU runtime'):verify_linux_runtime(d,'linux-amd64')
   for name in ['llama-server','libllama-server-impl.so','libggml-base.so','libggml-cpu-x64.so']:(lib/name).write_bytes(fixture())
   (lib/'llama-server').write_bytes(fixture(needed=['librequired.so','libc.so.6']))
   with self.assertRaisesRegex(ValueError,'Unresolved Linux dependency'):verify_linux_runtime(d,'linux-amd64')
   (lib/'librequired.so').write_bytes(fixture());self.assertEqual(len(verify_linux_runtime(d,'linux-amd64')),5)
   preferred=Path(d)/'lib/ollama';preferred.mkdir(parents=True)
   with self.assertRaisesRegex(ValueError,'Missing Linux CPU runtime'):verify_linux_runtime(d,'linux-amd64')
   preferred.rmdir();preferred.parent.rmdir()
   (lib/'librequired.so').write_bytes(fixture(183))
   with self.assertRaisesRegex(ValueError,'Wrong ELF target'):verify_linux_runtime(d,'linux-amd64')
   (lib/'librequired.so').write_bytes(fixture());(lib/'libggml-cuda.so').write_bytes(fixture())
   with self.assertRaisesRegex(ValueError,'Unexpected GPU runtime'):verify_linux_runtime(d,'linux-amd64')
if __name__=='__main__':unittest.main()
