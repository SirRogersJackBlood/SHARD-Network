#!/usr/bin/env sh
# Reproducible build of the SHARD docs site (Linux / macOS / Git Bash).
#   ./build.sh            build HTML into _build/html (warnings are errors)
#   ./build.sh check      also run the Phase 0 acceptance checks
#   ./build.sh linkcheck  also check every external link
set -eu
cd "$(dirname "$0")"

export SOURCE_DATE_EPOCH=1795219200   # 2026-11-21T00:00:00Z
export PYTHONHASHSEED=0

[ -d .venv ] || python3 -m venv .venv
if [ -x .venv/bin/python ]; then PY=.venv/bin/python; else PY=.venv/Scripts/python.exe; fi
"$PY" -m pip install -q --disable-pip-version-check -r requirements.txt

"$PY" -m sphinx -W --keep-going -E -b html docs _build/html

case "${1:-}" in
  check)     "$PY" tools/check_acceptance.py ;;
  linkcheck) "$PY" -m sphinx -b linkcheck docs _build/linkcheck ;;
esac
echo "Built: _build/html/index.html"
