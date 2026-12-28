"""Append reviewed download metadata to the private cumulative manifest."""
import argparse
import datetime
import json
import pathlib
import re
from urllib.parse import urlsplit

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("manifest", type=pathlib.Path)
parser.add_argument("output", type=pathlib.Path)
parser.add_argument("layer")
parser.add_argument("date", type=datetime.date.fromisoformat)
parser.add_argument("review", type=pathlib.Path)
args = parser.parse_args()
base = json.loads(pathlib.Path("internal/library/water.json").read_text())
manifest = json.loads(args.manifest.read_text())
if manifest.get("Water"):
    raise ValueError("Remove embedded snapshots before signing")
entries = manifest.setdefault("Packages", [])
name = "water-" + args.layer
source = next(r for r in base if r["ID"] == name)
review = next(r for r in json.loads(args.review.read_text()) if r["ID"] == name)
previous = max((r for r in base + entries if r["ID"] == name), key=lambda r:r["Version"])
date = args.date.isoformat()
if date <= previous["Version"] or review["Digest"] == previous["Digest"]:
    raise ValueError("Expected newer and changed content")
if not re.fullmatch("[a-f0-9]{64}", review["Digest"]) or not 0 < review["Size"] <= 8*1024**2:
    raise ValueError("Invalid reviewed metadata")
url = urlsplit(review["URL"])
if url.scheme != "https" or url.netloc != urlsplit(source["URL"]).netloc:
    raise ValueError("Unexpected provider")
entries.append(dict(source, Version=date, **{k:review[k] for k in ("URL","Digest","Size","Publisher")}))
manifest["Revision"] += 1
with args.output.open("x") as target:
    json.dump(manifest, target, separators=(",",":"))
