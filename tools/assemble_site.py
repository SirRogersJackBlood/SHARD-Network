"""Assemble the public website into _site/.

    python tools/assemble_site.py

    _site/            the landing page (site/)
    _site/docs/       the developer docs (Sphinx build of docs/)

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
    (OUT / ".nojekyll").write_text("", encoding="utf-8")
    print(f"site assembled in {OUT}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
