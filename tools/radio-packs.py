"""Generate private pack manifests from GitHub release lists. No device access."""
import json
import re
import sys
from pathlib import Path

def pack(repo, path, roles):
    releases = json.loads(Path(path).read_text())
    files = []
    versions = {}
    for role in roles:
        for release in sorted(releases, key=lambda r: r["published_at"] or "", reverse=True):
            tag = release["tag_name"]
            if release["draft"] or release["prerelease"] or not tag.startswith(role + "v"):
                continue
            tags = versions.setdefault(role.rstrip("-") or "firmware", [])
            if len(tags) >= 2 or tag in tags:
                continue
            assets = [a for a in release["assets"] if role or
                      (a["name"].startswith("firmware-") and a["name"].endswith(".zip"))]
            if not assets:
                raise ValueError(tag)
            tags.append(tag)
            for a in assets:
                url = a["browser_download_url"]
                if (not url.startswith(f"https://github.com/{repo}/releases/download/{tag}/")
                        or not re.fullmatch("sha256:[0-9a-f]{64}", a["digest"] or "")
                        or a["size"] <= 0 or a["state"] != "uploaded"):
                    raise ValueError(url)
                files.append(dict(tag=tag, url=url, size=a["size"], digest=a["digest"]))
    if len(versions) != len(roles) or any(len(v) != 2 for v in versions.values()):
        raise ValueError("Incomplete release history")
    return dict(repo=repo, versions=versions, files=files, bytes=sum(a["size"] for a in files))

if __name__ == "__main__":
    print(json.dumps([
        pack("meshtastic/firmware", sys.argv[1], [""]),
        pack("meshcore-dev/MeshCore", sys.argv[2], ["companion-", "repeater-", "room-server-"])
    ], indent=2))
