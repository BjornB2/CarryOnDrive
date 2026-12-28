"""Pin remote flasher files without shipping the web applications."""
import hashlib
import json
from pathlib import Path
import subprocess
from zipfile import ZipFile, ZIP_DEFLATED

out = Path("out")
def load(name):
    return json.loads((out / name).read_text())

packs = load("radio-packs.json")
for pack in packs:
    pack["web"] = []

def add(i, name, url, local):
    data = local.read_bytes()
    packs[i]["web"].append(dict(name=name, url=url, size=len(data),
                                digest="sha256:" + hashlib.sha256(data).hexdigest()))

mt = out / "web-flasher"
rev = subprocess.check_output(["git", "-C", mt, "rev-parse", "HEAD"], text=True).strip()
raw = f"https://raw.githubusercontent.com/meshtastic/web-flasher/{rev}/"
add(0, "LICENSE", raw + "LICENSE", mt / "LICENSE")
for folder in ("img", "data", "uf2", "rockchip", "favicon.ico"):
    src = mt / "public" / folder
    for f in sorted(src.rglob("*")) if src.is_dir() else [src]:
        if f.is_file() and f.suffix != ".md":
            add(0, f.relative_to(mt / "public").as_posix(), raw + f.relative_to(mt).as_posix(), f)
mirror = out / "mtmirror"
for f in [mirror / "index.html", *sorted((mirror / "_nuxt").glob("*"))]:
    name = f.relative_to(mirror).as_posix()
    add(0, name, "https://flasher.meshtastic.org/" + ("" if name == "index.html" else name), f)
mc = subprocess.check_output(["git", "-C", out/"flasher.meshcore.io", "rev-parse", "HEAD"], text=True).strip()
add(1, "source.zip", "https://codeload.github.com/meshcore-dev/flasher.meshcore.io/zip/" + mc, out/"mc-source.zip")
add(1, "css/material-symbols-outlined.woff2", "https://cdn.jsdelivr.net/npm/beercss@3.9.4/dist/cdn/material-symbols-outlined.woff2", out/"symbols.woff2")
software=json.loads(Path("internal/library/software.json").read_text())
for pack,network in zip(packs,["meshtastic","meshcore"]):
    item=next(x for x in software if x["ID"]==network+"-web")
    pack["client"]=dict(tag=network+"-client",url=item["URL"],digest="sha256:"+item["Digest"],size=item["Size"],name=item["Version"])
    pack["bytes"]+=item["Size"]
    pack["revision"] = hashlib.sha256(json.dumps(pack, sort_keys=True).encode()).hexdigest()[:12]
    pack["bytes"] += sum(a["size"] for a in pack["web"])

for pack,network,version,url,digest,store in [
    (packs[0],"meshtastic","2.8.5","https://github.com/meshtastic/Meshtastic-Android/releases/download/v2.8.5/androidApp-fdroid-universal-release.apk","0ede6cdc7158c8ef38d901f74f1fed8f92427b054f1886ca7ce229f5c58f75bd","1586432531"),
    (packs[1],"meshcore","1.52.0","https://files.liamcottle.net/MeshCore/v1.52.0/MeshCore-v1.52.0+83-6c99e0b2-android.apk","d4e18811c72f170192e4d6a4323a41d821966d7a91d375b5c7663411fb0e8305","6742354151")
]:
    apk=out/(network+".apk")
    assert hashlib.sha256(apk.read_bytes()).hexdigest()==digest
    pack["android"]=dict(tag=network+"-client",url=url,digest="sha256:"+digest,size=apk.stat().st_size,name=version)
    pack["store"]="https://apps.apple.com/app/id"+store
    pack["bytes"]+=apk.stat().st_size

with ZipFile("cmd/launcher/pack-index.zip","w",ZIP_DEFLATED) as z:
    def write(name,obj):
        z.writestr(name,json.dumps(obj))
    write("packs.json",packs)
    mtlist = load("mtlist.json")
    mtlist["pullRequests"] = []
    stable = [x for x in mtlist["releases"]["stable"] if x["id"] in packs[0]["versions"]["firmware"]]
    assert len(stable)==2
    mtlist["releases"] = dict(stable=stable,alpha=[])
    write("0/localapi/github/firmware/list",mtlist)
    write("0/localapi/resource/deviceHardware",load("hardware.json"))
    for r in load("firmware30.json"):
        if r["tag_name"] in packs[0]["versions"]["firmware"]:
            v=r["tag_name"][1:]
            z.writestr("0/firmware/"+v+"/release_notes.md",r["body"] or "")
            for a in r["assets"]:
                if a["name"].endswith(".json"):
                    data=subprocess.check_output(["curl","-fsSL",a["browser_download_url"]])
                    assert hashlib.sha256(data).hexdigest()==a["digest"][7:]
                    z.writestr("0/firmware/"+v+"/"+a["name"],data)
    releases=[]
    for role,tags in packs[1]["versions"].items():
        for tag in tags:
            files=[dict(name=f["url"].split("/")[-1],url="/firmware/"+tag+"/"+f["url"].split("/")[-1]) for f in packs[1]["files"] if f["tag"]==tag]
            releases.append(dict(type=role,version=tag.split("-v")[-1],notes="",files=files))
    write("1/releases",releases)
