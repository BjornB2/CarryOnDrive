#!/bin/sh
set -eu
mkdir -p out/defs/Launchers
python3 - <<'PY'
import json,pathlib
root=pathlib.Path.cwd()
source=root/'internal/library/software.json'
target=root/'out/defs/software.json'
items=json.loads(source.read_text())
assert items[0]["Version"]=="4.16"
target.write_text(json.dumps(items[1:]))
(root/'out/defs/manifest.json').write_text(json.dumps(dict(Revision=1,Packages=items[:1])))
(root/'out/defs/overlay.json').write_text(json.dumps({"Replace":{str(source):str(target)}}))
PY
python3 tools/sign-definitions.py out/defs/manifest.json out/defs/definitions.cod
./dev build -overlay out/defs/overlay.json -o out/defs/Launchers/CarryOnDrive ./cmd/launcher
python3 - <<'PY'
import http.server,threading,os,subprocess,pathlib
class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path!="/definitions.cod":return self.send_error(404)
        self.send_response(200)
        self.end_headers()
        self.wfile.write(pathlib.Path("out/defs/definitions.cod").read_bytes())
with http.server.HTTPServer(("127.0.0.1",0),Handler) as srv:
    threading.Thread(target=srv.serve_forever,daemon=True).start()
    env=dict(os.environ,COD_TEST_VOLUME="/Volumes/TEST",COD_DEFINITIONS_URL=f"http://127.0.0.1:{srv.server_port}/definitions.cod",COD_CHECK_ONLINE="1",COD_RUFUS="1",COD_UPDATES="1",COD_AUTOMATIC="1")
    subprocess.run(["node","tests/guides.mjs","out/defs"],env=env,check=True)
PY
