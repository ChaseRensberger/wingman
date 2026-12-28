import gzip
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

root = Path(__file__).resolve().parent
os.chdir(root.parent)
target = "wasm32-unknown-unknown"
subprocess.run(["cargo", "build", "--locked", "--release", "--lib", "--target", target], check=True)
metadata = json.loads(subprocess.check_output(["cargo", "metadata", "--locked", "--format-version=1", "--filter-platform", target]))
wasm = Path(metadata["target_directory"]) / target / "release/wingman_app.wasm"
highlights = next(Path(p["manifest_path"]).parent / "vendor/highlights.wasm" for p in metadata["packages"] if p["name"] == "rune-highlights")
with tempfile.TemporaryDirectory(dir=root, prefix=".build-") as work:
    out = Path(work) / "dist"
    shutil.copytree(root / "public", out)
    subprocess.run(["wasm-bindgen", "--target", "web", "--no-typescript", "--out-name", "app", "--out-dir", out, wasm], check=True)
    shutil.copy(highlights, out)
    for name in ("index.html", "manifest.json"):
        (out / ("legacy-" + name)).write_text((out / name).read_text().replace("/app/", "/console/"))
    assets = {}
    for path in sorted(out.rglob("*")):
        if not path.is_file():
            continue
        data = path.read_bytes()
        assets["/app/" + path.relative_to(out).as_posix()] = hashlib.sha256(data).hexdigest()
        if path.suffix in (".wasm", ".js") and len(data) > 2048:
            path.with_suffix(path.suffix + ".gz").write_bytes(gzip.compress(data, compresslevel=6, mtime=0))
            if path.suffix == ".wasm":
                path.unlink()
    manifest = json.dumps(assets)
    worker = (root / "sw.js").read_text()
    revision = hashlib.sha256((worker + manifest).encode()).hexdigest()[:16]
    (out / "sw.js").write_text(worker.replace("__REVISION__", revision).replace("__ASSETS__", json.dumps(list(assets))))
    dest = root / "dist"
    if dest.exists():
        dest.rename(Path(work) / "previous")
    out.rename(dest)
