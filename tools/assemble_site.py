"""Assemble the public website into _site/.

    python tools/assemble_site.py

    _site/            the landing page (site/)
    _site/docs/       the developer docs (Sphinx build of docs/)
    _site/app/        the operator console (Vite build of app/; needs Node.js and npm)

Used by the GitHub Pages workflow and for local previews. Warnings fail the docs build.
"""
from __future__ import annotations

import os
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "_site"


def main() -> int:
    env = dict(os.environ, SOURCE_DATE_EPOCH="1795219200", PYTHONHASHSEED="0")
    if OUT.exists():
        shutil.rmtree(OUT)
    shutil.copytree(ROOT / "site", OUT)
    r = subprocess.run([sys.executable, "-m", "sphinx", "-q", "-W", "--keep-going", "-E", "-b", "html",
                        str(ROOT / "docs"), str(OUT / "docs"), "-d", str(ROOT / "_build" / "site-doctrees")],
                       env=env)
    if r.returncode != 0:
        return r.returncode
    shutil.rmtree(OUT / "docs" / ".doctrees", ignore_errors=True)

    app = ROOT / "app"
    if (app / "package.json").exists():
        npm = shutil.which("npm") or shutil.which("npm.cmd")
        if not npm:
            print("npm not found: the operator console needs Node.js to build", file=sys.stderr)
            return 1
        if not (app / "node_modules").exists():
            if subprocess.run([npm, "ci", "--no-fund", "--no-audit"], cwd=app).returncode != 0:
                return 1
        for script in ("test", "build"):
            if subprocess.run([npm, "run", script], cwd=app).returncode != 0:
                return 1
        shutil.copytree(app / "dist", OUT / "app")
    (OUT / ".nojekyll").write_text("", encoding="utf-8")
    print(f"site assembled in {OUT}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
