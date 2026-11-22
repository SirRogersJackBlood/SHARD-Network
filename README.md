# SHARD Network — Phase 0 documentation site

SHARD (short form SHRD) is a private-compute network design in which no single machine holds a
secret worth stealing: nodes run on consumer laptops and desktops, TPM 2.0 gates membership, and
privacy comes from threshold keys, zero-knowledge proofs and threshold FHE.

**Status: design draft, not live.** This repository holds the specification site only.

## Build

Windows (PowerShell):

```powershell
.\build.ps1 -Check
```

Linux / macOS / Git Bash:

```sh
./build.sh check
```

Output: `_build/html/index.html`. The build pins every dependency in `requirements.txt`, treats
Sphinx warnings as errors and fixes `SOURCE_DATE_EPOCH`.

Other checks:

- `python tools/check_acceptance.py --repro` builds twice and verifies byte-identical output.
- `.\build.ps1 -LinkCheck` checks every external source link.

## Layout

| Path | Contents |
|---|---|
| `docs/*.md` | The 14 site pages (MyST Markdown) |
| `docs/diagrams/*.svg` | Diagram sources (hand-written SVG) |
| `docs/conf.py` | Sphinx + Furo configuration |
| `tools/check_acceptance.py` | Phase 0 acceptance checklist, automated |
