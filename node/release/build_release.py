"""Build a reproducible shard-enroll release.

    python release/build_release.py --version 0.1.0 [--base-url URL] [--sign-key KEY]

Run from node/. Output goes to ../dist/shard-enroll/<version>/:

    shard-enroll-<version>-windows-amd64.zip
    shard-enroll-<version>-linux-amd64.tar.gz
    shard-enroll-<version>-linux-arm64.tar.gz
    install.ps1, install.sh          installers with this version and URL filled in
    SHA256SUMS                       hashes of everything above
    SHA256SUMS.sig                   ssh-keygen signature (only with --sign-key)
    BUILDINFO                        Go version and flags, to reproduce the build

Two runs with the same Go version and source produce byte-identical files (check with
--verify-repro). Requires Go on PATH; signing requires ssh-keygen.
"""
from __future__ import annotations

import argparse
import gzip
import hashlib
import io
import os
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
import zipfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
MODULE = HERE.parent
REPO = MODULE.parent
TARGETS = [("windows", "amd64"), ("linux", "amd64"), ("linux", "arm64")]
EPOCH = 1795219200  # 2026-11-21T00:00:00Z, same as the docs build
NAMESPACE = "shard-release"


COMMANDS = {"shard-enroll": "toolVersion", "shard-node": "version"}


def go_build(goos: str, goarch: str, version: str, cmd: str, out: Path) -> None:
    env = dict(os.environ, GOOS=goos, GOARCH=goarch, CGO_ENABLED="0", GOFLAGS="-mod=readonly")
    ldflags = f"-s -w -buildid= -X main.{COMMANDS[cmd]}={version}"
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-ldflags", ldflags,
                    "-o", str(out), f"./cmd/{cmd}"], cwd=MODULE, env=env, check=True)


def payload(goos: str, binaries: dict[str, Path], version: str) -> list[tuple[str, bytes, int]]:
    """(archive path, bytes, mode) for every file in a release archive, sorted."""
    ext = ".exe" if goos == "windows" else ""
    files = [(f"{cmd}{ext}", path.read_bytes(), 0o755) for cmd, path in binaries.items()]
    # Windows archives get the PowerShell installer; Linux archives the shell installer and unit.
    for p in sorted((MODULE / "scripts").iterdir()):
        wanted = p.suffix == ".ps1" if goos == "windows" else p.suffix in (".sh", ".service")
        if p.is_file() and wanted:
            files.append(("scripts/" + p.name, p.read_bytes(), 0o644 if p.suffix == ".service" else 0o755))
    files.append(("allowlist.json", (MODULE / "allowlist.json").read_bytes(), 0o644))
    files.append(("README.txt", (HERE / "README.txt.in").read_text(encoding="utf-8")
                  .replace("@VERSION@", version).encode(), 0o644))
    for p in sorted((MODULE / "roots").rglob("*")):
        if p.is_file():
            files.append(("roots/" + p.relative_to(MODULE / "roots").as_posix(), p.read_bytes(), 0o644))
    return sorted(files)


def write_zip(path: Path, files, top: str) -> None:
    dirs = sorted({f"{top}/" + "/".join(n.split("/")[:i]) + "/"
                   for n, _, _ in files for i in range(0, n.count("/") + 1)})
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for d in dirs:  # explicit directory entries: some extractors need them
            info = zipfile.ZipInfo(d.replace("//", "/"), date_time=(2026, 11, 21, 0, 0, 0))
            info.external_attr = (stat.S_IFDIR | 0o755) << 16 | 0x10
            info.create_system = 3
            z.writestr(info, b"")
        for name, data, mode in files:
            info = zipfile.ZipInfo(f"{top}/{name}", date_time=(2026, 11, 21, 0, 0, 0))
            info.external_attr = (stat.S_IFREG | mode) << 16
            info.compress_type = zipfile.ZIP_DEFLATED
            info.create_system = 3
            z.writestr(info, data)


def write_tgz(path: Path, files, top: str) -> None:
    raw = io.BytesIO()
    with tarfile.open(fileobj=raw, mode="w", format=tarfile.PAX_FORMAT) as t:
        for name, data, mode in files:
            info = tarfile.TarInfo(f"{top}/{name}")
            info.size, info.mode, info.mtime = len(data), mode, EPOCH
            info.uid = info.gid = 0
            info.uname = info.gname = ""
            t.addfile(info, io.BytesIO(data))
    with open(path, "wb") as f, gzip.GzipFile(fileobj=f, mode="wb", mtime=0, filename="") as g:
        g.write(raw.getvalue())


def sha256(p: Path) -> str:
    return hashlib.sha256(p.read_bytes()).hexdigest()


def build(version: str, base_url: str, sign_key: str | None, out: Path) -> None:
    if out.exists():
        shutil.rmtree(out)
    out.mkdir(parents=True)
    pubkey = ""
    if sign_key:
        pubkey = Path(sign_key + ".pub").read_text(encoding="utf-8").strip()

    with tempfile.TemporaryDirectory() as tmp:
        for goos, goarch in TARGETS:
            binaries = {}
            for cmd in COMMANDS:
                binaries[cmd] = Path(tmp) / f"{cmd}-{goos}-{goarch}"
                go_build(goos, goarch, version, cmd, binaries[cmd])
            top = f"shard-enroll-{version}-{goos}-{goarch}"
            files = payload(goos, binaries, version)
            if goos == "windows":
                write_zip(out / f"{top}.zip", files, top)
            else:
                write_tgz(out / f"{top}.tar.gz", files, top)

    for name in ("install.ps1", "install.sh"):
        text = (HERE / f"{name}.in").read_text(encoding="utf-8")
        text = text.replace("@VERSION@", version).replace("@BASE_URL@", base_url).replace("@SIGNER@", pubkey)
        newline = "\r\n" if name.endswith(".ps1") else "\n"
        (out / name).write_bytes(text.replace("\r\n", "\n").replace("\n", newline).encode("utf-8"))

    go_version = subprocess.run(["go", "env", "GOVERSION"], capture_output=True, text=True, check=True).stdout.strip()
    (out / "BUILDINFO").write_text(
        f"shard-enroll {version}\ngo {go_version}\n"
        f"flags: CGO_ENABLED=0 go build -trimpath -buildvcs=false "
        f"-ldflags '-s -w -buildid= -X main.toolVersion={version}'\n"
        f"archives: fixed mtime {EPOCH}, uid/gid 0, sorted entries\n", encoding="utf-8", newline="\n")

    sums = "".join(f"{sha256(p)}  {p.name}\n" for p in sorted(out.iterdir()) if p.is_file())
    (out / "SHA256SUMS").write_text(sums, encoding="utf-8", newline="\n")
    if sign_key:
        subprocess.run(["ssh-keygen", "-Y", "sign", "-q", "-f", sign_key, "-n", NAMESPACE,
                        str(out / "SHA256SUMS")], check=True)


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--version", required=True)
    ap.add_argument("--base-url", default="", help="URL the release files will be served from (no trailing slash)")
    ap.add_argument("--sign-key", help="ssh private key used to sign SHA256SUMS")
    ap.add_argument("--out", help="output directory (default: dist/shard-enroll/<version>)")
    ap.add_argument("--verify-repro", action="store_true", help="build twice and compare the archives")
    a = ap.parse_args()

    out = Path(a.out) if a.out else REPO / "dist" / "shard-enroll" / a.version
    build(a.version, a.base_url.rstrip("/"), a.sign_key, out)
    if a.verify_repro:
        with tempfile.TemporaryDirectory() as tmp:
            again = Path(tmp) / "again"
            build(a.version, a.base_url.rstrip("/"), None, again)
            for p in sorted(out.glob("shard-enroll-*")):
                if sha256(p) != sha256(again / p.name):
                    print(f"NOT reproducible: {p.name}")
                    return 1
            print("reproducible: second build produced identical archives")
    print((out / "SHA256SUMS").read_text(encoding="utf-8"), end="")
    print(f"release written to {out}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
