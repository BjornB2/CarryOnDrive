"""Sign reviewed, cumulative JSON definitions locally. Never ship the signing key."""
import argparse, pathlib, subprocess, json, tempfile
p=argparse.ArgumentParser()
p.add_argument("manifest",type=pathlib.Path)
p.add_argument("output",type=pathlib.Path)
p.add_argument("--key",default="out/private/definitions.pem")
a=p.parse_args()
raw=a.manifest.read_bytes()
assert json.loads(raw)["Revision"]>0
pub=subprocess.check_output(["openssl","pkey","-in",a.key,"-pubout","-outform","DER"])
if pub!=pathlib.Path("internal/library/definitions.pub").read_bytes():
    raise ValueError("Wrong signing key")
with tempfile.NamedTemporaryFile() as f:
    f.write(raw)
    f.flush()
    sig=subprocess.check_output(["openssl","pkeyutl","-sign","-rawin","-inkey",a.key,"-in",f.name])
a.output.write_bytes(sig+raw)
