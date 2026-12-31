"""Exercise the same disposable image used by production. No project code runs here."""
import argparse
import base64
import json
from pathlib import Path
import socket
import subprocess
import time

ROOT = Path(__file__).resolve().parents[2]
OPTIONS = argparse.ArgumentParser()
OPTIONS.add_argument("--socket", action="store_true")
OPTIONS.add_argument("--preflight", action="store_true")
args = OPTIONS.parse_args()


def run(*requests):
    proc = None
    if args.socket:
        conn = socket.socket(socket.AF_UNIX)
        conn.settimeout(160)
        conn.connect("/run/xom-agent/rpc/project.sock")
        reader = conn.makefile("rb")
        writer = conn.makefile("wb")
    else:
        proc = subprocess.Popen(["sh", ROOT / "runtime/project/run.sh"],
                                stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        reader, writer = proc.stdout, proc.stdin
    try:
        for request in requests:
            writer.write(json.dumps(request).encode() + b"\n")
            writer.flush()
            result = json.loads(reader.readline(13 << 20))
            if not result.get("ok"):
                raise RuntimeError(result.get("log", "runner failed"))
            print(request["action"], result["log"][-450:], flush=True)
        return result
    finally:
        writer.close()
        reader.close()
        if proc:
            if proc.wait(timeout=15) != 0:
                raise RuntimeError("runner exited abnormally")
        else:
            conn.close()
            # Wait for Docker --rm and systemd's single connection slot.
            time.sleep(2)


def build(files):
    return run({"action": "build", "files": files})["web"]


def preview(files, web, *actions):
    return run({"action": "open", "width": 390, "files": files, "web": web}, *actions)


def fixture(folder):
    root = ROOT / "scripts/tests/projects" / folder
    return {p.relative_to(root).as_posix(): p.read_text(encoding="utf-8")
            for p in root.rglob("*") if p.is_file()}


static = {"index.html": '<!doctype html><html><body><script src="js/check.js"></script></body></html>',
          "js/check.js": 'console.log("JS_OK",document.cookie.length,localStorage.length)',
          "tests/isolation.test.mjs": """
import assert from 'node:assert/strict';
import { existsSync, writeFileSync } from 'node:fs';
import { networkInterfaces } from 'node:os';
assert.notEqual(process.getuid(),0);
assert.equal(process.env.CODEX_HOME,undefined);
assert.ok(Object.values(networkInterfaces()).flat().every(n=>n.internal));
for (const file of ['/data','/var/run/docker.sock','/run/xom-agent','/tmp/other-project']) {
  assert.equal(existsSync(file),false);
}
assert.throws(()=>writeFileSync('/opt/runner/forbidden','x'));
writeFileSync('/tmp/other-project','private fixture');
"""}
web = build(static)
if "JS_OK 0 0" not in preview(static, web)["log"]:
    raise RuntimeError("isolated JS preview failed")
if not args.preflight:
    studio = {"index.html": """<!doctype html>
<style>body{margin:0;height:2500px} input,a{position:absolute;left:10px}
#text{top:10px} #slider{top:50px;width:250px} #file{top:100px} #save{top:150px}</style>
<input id="text" oninput="console.log('TEXT',this.value)">
<input id="slider" type="range" oninput="console.log('RANGE',this.value)">
<input id="file" type="file" onchange="console.log('FILE',this.files[0].name)">
<a id="save" download="report.txt" href="data:text/plain,studio-export">Save</a>
<script>window.addEventListener('scroll',()=>console.log('SCROLL',scrollY));</script>"""}
    result = preview(studio, build(studio),
        {"action": "click", "x": 50, "y": 20},
        {"action": "text", "text": "Tiếng Việt"},
        {"action": "drag", "x": 138, "y": 59, "toX": 235, "toY": 59},
        {"action": "upload", "file": {"name": "sample.txt", "mediaType": "text/plain", "data": "b2s="}},
        {"action": "scroll", "x": 320, "y": 300, "deltaY": 400},
        {"action": "scroll", "x": 320, "y": 300, "deltaY": -800},
        {"action": "click", "x": 30, "y": 159})
    if (not all(marker in result["log"] for marker in ("TEXT Tiếng Việt", "RANGE 9", "FILE sample.txt", "SCROLL 400"))
            or result.get("exportName") != "report.txt"
            or base64.b64decode(result.get("exported", "")) != b"studio-export"):
        raise RuntimeError("review studio interaction failed")
    photo = fixture("photo")
    web = build(photo)
    # Portable gray pixel PNG, generated from the standard library.
    import struct
    import zlib

    def chunk(kind, data):
        return (struct.pack(">I", len(data)) + kind + data
                + struct.pack(">I", zlib.crc32(kind + data)))

    png = (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 2, 0, 0, 0))
           + chunk(b"IDAT", zlib.compress(bytes([0, 100, 129, 171]))) + chunk(b"IEND", b""))
    actions = [{"action": "upload", "image": {"mediaType": "image/png",
                "data": base64.b64encode(png).decode()}}]
    for x, y in [(275, 531), (260, 598), (56, 456), (56, 456), (317, 42)]:
        actions.append({"action": "click", "x": x, "y": y})
    result = preview(photo, web, *actions)
    if "Rendered Before" not in result["log"] or not result.get("exported"):
        raise RuntimeError("photo export failed")
    sqlite = fixture("sqlite")
    if "SQLite ready" not in preview(sqlite, build(sqlite))["log"]:
        raise RuntimeError("SQLite preview failed")
print("PASS")
