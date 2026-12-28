"""Offline smoke test on macOS. Pass a build's Portable directory. Uses a disposable home for the data."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.request

source = Path(sys.argv[1]).resolve() / "Start macOS"
subprocess.run(["codesign", "--verify", "--all-architectures", source], check=True)
profile = '(version 1)(allow default)(deny network-outbound)(allow network-outbound (remote ip "localhost:*"))'
for arch in sys.argv[2:] or ["arm64", "x86_64"]:
    with tempfile.TemporaryDirectory(prefix="COD first start ") as folder:
        root = Path(folder)
        launcher = root / source.name
        shutil.copy2(source, launcher)
        # Intercept the system browser handoff, never touch a real browser profile.
        opener = root / "open"
        opener.write_text('#!/bin/sh\necho "$1" > "$0.url"\n')
        opener.chmod(0o700)
        for run in ("new", "restart"):
            start = time.monotonic()
            link = root / "open.url"
            env = dict(os.environ, PATH=folder + ":" + os.environ["PATH"])
            proc = subprocess.Popen(["sandbox-exec","-p",profile,"arch","-"+arch,launcher], env=env)
            try:
                while not link.exists() or not link.stat().st_size:
                    assert proc.poll() is None and time.monotonic()-start < 30
                    time.sleep(.05)
                origin, key = link.read_text().strip().split("/#")
                link.unlink()
                assert origin.startswith("http://127.0.0.1:")
                assert b"<html" in urllib.request.urlopen(origin, timeout=5).read()
                def api(action):
                    req = urllib.request.Request(origin+"/api/"+action,data=b"{}",headers={"Origin":origin,"X-Session":key})
                    with urllib.request.urlopen(req,timeout=10) as reply:
                        return json.loads(reply.read() or "null")
                while not json.loads(urllib.request.urlopen(origin+"/api/startup", timeout=5).read())["Ready"]:
                    assert proc.poll() is None and time.monotonic()-start < 30
                    time.sleep(.05)
                key = api("session")
                status = api("status")
                assert status["Mode"]=="write" and Path(status["Path"]).samefile(root/"CarryOnData")
                print(arch,run,"PASS",round(time.monotonic()-start,2),"s",status.get("Free"),"bytes free")
                api("stop")
                assert proc.wait(timeout=12)==0
                records=[json.loads(line) for line in (root/"CarryOnData/Config/Logs/operations.jsonl").read_text().splitlines()]
                assert {"launcher.started","launcher.ready","launcher.closed"}.issubset({r["Event"] for r in records})
                assert key not in json.dumps(records)
            finally:
                if proc.poll() is None:
                    proc.terminate()
                    proc.wait(timeout=12)
