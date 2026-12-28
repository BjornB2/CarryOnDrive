"""Rebuild device labels from the exact Meshtastic ZIPs in out/radio."""
import hashlib
import json
from pathlib import Path
from zipfile import ZipFile

boards = {}
for item in json.loads(Path("internal/library/software.json").read_text()):
    if not item["ID"].startswith("meshtastic-") or not item["URL"].endswith(".zip"):
        continue
    path = Path("out/radio") / item["URL"].split("/")[-1]
    if hashlib.sha256(path.read_bytes()).hexdigest() != item["Digest"]:
        raise ValueError(path)
    with ZipFile(path) as archive:
        targets = sorted({json.loads(archive.read(f))["platformioTarget"]
                          for f in archive.namelist() if f.endswith(".mt.json")})
        boards[item["ID"]] = {"version": item["Version"], "targets": targets}
Path("web/radio-boards.json").write_text(json.dumps(boards, indent=2)+"\n")
