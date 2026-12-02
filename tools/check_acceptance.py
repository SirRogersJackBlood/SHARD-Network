"""Phase 0 acceptance checks for the SHARD docs site.

Run from the repository root:

    python tools/check_acceptance.py           # content checks
    python tools/check_acceptance.py --repro   # also build twice and compare every output byte

Exit code 0 means every check passed. Items marked PENDING are reported but do not fail the
run: they are security-path rows whose primitive has not been chosen yet (Phase 1 work).
"""
from __future__ import annotations

import argparse
import hashlib
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DOCS = ROOT / "docs"

REQUIRED_PAGES = [
    "index", "why", "threat-model", "architecture", "node-hardware", "node-os-attestation",
    "identity-keys", "privacy-layer", "crypto-register", "known-limits", "open-decisions",
    "roadmap", "glossary", "contributing",
    "plain-english", "compare", "built-to-last", "test-your-hardware", "rollout",
    "node-incentives", "token", "operator-api", "node-software",
    "data-availability", "zk-layer", "private-transfers", "caches", "developers", "chain",
]
SPEC_PAGES = [
    "threat-model", "architecture", "node-hardware", "node-os-attestation", "identity-keys",
    "privacy-layer", "crypto-register", "known-limits", "node-incentives", "token", "operator-api",
    "node-software", "data-availability", "zk-layer", "private-transfers", "caches", "chain",
]

# Names of other projects. Any line that mentions one must carry a link on that line.
OTHER_PROJECTS = re.compile(
    r"Secret Network|Secret's|\bSecret\b(?= (itself|forum|2026|,|\|))|SCRT|Zero Network|"
    r"Zerion|Axelar|wiretap\.fail|tee\.fail|faulTPM|TPM Genie|CometBFT chain"
)
LINK = re.compile(r"\]\(https?://|href=\"https?://")

PROJECT_PRIMITIVES = ["Refracting Light", "QTL"]
OFF_PATH = re.compile(r"not on the security path", re.I)

QUANTUM_MISUSE = re.compile(r"(?<!post-)(?<!post )\bquantum[ -](encrypt\w*|cryptograph\w*)", re.I)

PROMISES = re.compile(
    r"\bAPY\b|\bAPR\b|\byields?\b|price target|token price of|expected returns?|"
    r"guaranteed|airdrop|\blaunch(es|ing)? (on|in|by) (Q[1-4]|January|February|March|April|May|"
    r"June|July|August|September|October|November|December|20\d\d)",
    re.I,
)

STANDARD_REF = re.compile(r"FIPS \d+|SP 800-\d+|RFC \d+|TCG|draft-ietf-[\w-]+|Shamir 1979")
RASTER = {".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp"}
IMAGE_REF = re.compile(r"```\{(?:image|figure)\}\s+(\S+)|!\[[^\]]*\]\(([^)]+)\)")

failures: list[str] = []
pending: list[str] = []


def fail(msg: str) -> None:
    failures.append(msg)


SITE = ROOT / "site"


def pages() -> dict[str, list[str]]:
    """Docs pages keyed by stem, plus landing-page HTML keyed by its path under site/."""
    out = {p.stem: p.read_text(encoding="utf-8").splitlines() for p in sorted(DOCS.glob("*.md"))}
    for p in sorted(SITE.rglob("*.html")):
        out["site/" + p.relative_to(SITE).as_posix()] = p.read_text(encoding="utf-8").splitlines()
    return out


def check_pages_exist(src: dict[str, list[str]]) -> None:
    for name in REQUIRED_PAGES:
        if name not in src:
            fail(f"[pages] missing page docs/{name}.md")


def check_source_links(src: dict[str, list[str]]) -> None:
    for name, lines in src.items():
        for i, line in enumerate(lines, 1):
            if line.lstrip().startswith("#"):
                continue  # headings
            if OTHER_PROJECTS.search(line) and not LINK.search(line):
                fail(f"[sources] {name}.md:{i}: mentions another project without a link: {line.strip()[:90]}")


def check_register(src: dict[str, list[str]]) -> None:
    rows = [l for l in src.get("crypto-register", []) if l.startswith("|") and not l.startswith("|---")]
    if not rows:
        fail("[register] no table found on crypto-register.md")
        return
    header = [c.strip() for c in rows[0].strip("|").split("|")]
    try:
        i_prim, i_std, i_path = header.index("Primitive"), header.index("Standard"), header.index("Security path")
    except ValueError:
        fail(f"[register] unexpected header: {header}")
        return
    for row in rows[1:]:
        cells = [c.strip() for c in row.strip("|").split("|")]
        prim, std, on_path = cells[i_prim], cells[i_std], cells[i_path]
        if on_path.startswith("Yes"):
            if STANDARD_REF.search(std):
                continue
            if "once chosen" in on_path:
                pending.append(f"[register] '{prim}': standard named once the primitive is chosen in Phase 1")
            else:
                fail(f"[register] '{prim}' is on the security path but names no standard: {std}")
        for p in PROJECT_PRIMITIVES:
            if p in prim and not OFF_PATH.search(row):
                fail(f"[register] '{prim}' row is not marked 'not on the security path'")


def check_project_primitives(src: dict[str, list[str]]) -> None:
    for name, lines in src.items():
        text = "\n".join(lines)
        for p in PROJECT_PRIMITIVES:
            if re.search(rf"\b{re.escape(p)}\b", text) and not OFF_PATH.search(text):
                fail(f"[primitives] {name}.md mentions {p} but never says 'not on the security path'")


def check_wording(src: dict[str, list[str]]) -> None:
    for name, lines in src.items():
        for i, line in enumerate(lines, 1):
            if QUANTUM_MISUSE.search(line):
                fail(f"[wording] {name}.md:{i}: quantum wording for a classical algorithm: {line.strip()[:90]}")
            if PROMISES.search(line):
                fail(f"[promises] {name}.md:{i}: possible price/return/date promise: {line.strip()[:90]}")
            if re.search(r"\bSLUR\b", line, re.I):
                fail(f"[name] {name}.md:{i}: old working name still present")


def check_spec_sections(src: dict[str, list[str]]) -> None:
    for name in SPEC_PAGES:
        text = "\n".join(src.get(name, []))
        for label in ("Decided", "Open", "Would change if"):
            if f">{label}</span>" not in text:
                fail(f"[spec] {name}.md has no '{label}' statement")


def check_diagrams(src: dict[str, list[str]]) -> None:
    # Photographs on the landing page are not diagrams; they live in site/assets/photos/.
    for path in [*DOCS.rglob("*"), *SITE.rglob("*")]:
        if path.suffix.lower() in RASTER and "_build" not in path.parts and "photos" not in path.parts:
            fail(f"[diagrams] raster image in repo (commit SVG source instead): {path.relative_to(ROOT)}")
    for name, lines in src.items():
        for m in IMAGE_REF.finditer("\n".join(lines)):
            ref = m.group(1) or m.group(2)
            if ref.startswith("http"):
                fail(f"[diagrams] {name}.md uses a remote image: {ref}")
                continue
            target = (DOCS / ref).resolve()
            if target.suffix.lower() != ".svg":
                fail(f"[diagrams] {name}.md image is not SVG source: {ref}")
            elif not target.exists():
                fail(f"[diagrams] {name}.md image not found: {ref}")
            elif "<svg" not in target.read_text(encoding="utf-8"):
                fail(f"[diagrams] {ref} is not SVG text")


def tree_hash(root: Path) -> dict[str, str]:
    return {str(p.relative_to(root)).replace("\\", "/"): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in sorted(root.rglob("*")) if p.is_file()}


def check_reproducible() -> None:
    env = dict(os.environ, SOURCE_DATE_EPOCH="1795219200", PYTHONHASHSEED="0")
    with tempfile.TemporaryDirectory() as tmp:
        outs = []
        for n in (1, 2):
            out = Path(tmp) / f"b{n}"
            r = subprocess.run([sys.executable, "-m", "sphinx", "-q", "-W", "-E", "-b", "html",
                                str(DOCS), str(out), "-d", str(Path(tmp) / f"d{n}")],
                               env=env, capture_output=True, text=True)
            if r.returncode != 0:
                fail(f"[repro] build {n} failed:\n{r.stderr}")
                return
            outs.append(tree_hash(out))
        a, b = outs
        diff = sorted(k for k in a.keys() | b.keys() if a.get(k) != b.get(k))
        if diff:
            fail(f"[repro] {len(diff)} output files differ between two builds: {diff[:10]}")
        else:
            print(f"  repro: two clean builds produced identical output ({len(a)} files)")


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--repro", action="store_true", help="build twice and compare output")
    args = ap.parse_args()

    src = pages()
    check_pages_exist(src)
    check_source_links(src)
    check_register(src)
    check_project_primitives(src)
    check_wording(src)
    check_spec_sections(src)
    check_diagrams(src)
    if args.repro:
        check_reproducible()

    for p in pending:
        print("PENDING", p)
    for f in failures:
        print("FAIL   ", f)
    if failures:
        print(f"\n{len(failures)} check(s) failed.")
        return 1
    print(f"All acceptance checks passed ({len(pending)} pending item(s)).")
    return 0


if __name__ == "__main__":
    sys.exit(main())
