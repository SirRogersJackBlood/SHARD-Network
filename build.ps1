# Reproducible build of the SHARD docs site (Windows PowerShell 5.1+).
#
#   .\build.ps1              build HTML into _build\html (warnings are errors)
#   .\build.ps1 -Check       also run the Phase 0 acceptance checks
#   .\build.ps1 -LinkCheck   also check every external link
#   .\build.ps1 -Clean       delete _build first
param([switch]$Check, [switch]$LinkCheck, [switch]$Clean)
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

# Fixed epoch (2026-11-21T00:00:00Z) so any date Sphinx emits is the same on every machine.
$env:SOURCE_DATE_EPOCH = "1795219200"
$env:PYTHONHASHSEED = "0"

if (-not (Test-Path .venv)) {
    python -m venv .venv
    if (-not $?) { throw "could not create .venv" }
}
$py = Join-Path $PSScriptRoot ".venv\Scripts\python.exe"
& $py -m pip install -q --disable-pip-version-check -r requirements.txt
if ($LASTEXITCODE -ne 0) { throw "pip install failed" }

if ($Clean -and (Test-Path _build)) { Remove-Item -Recurse -Force _build }

& $py -m sphinx -W --keep-going -E -b html docs _build\html
if ($LASTEXITCODE -ne 0) { throw "sphinx build failed" }

if ($Check) {
    & $py tools\check_acceptance.py
    if ($LASTEXITCODE -ne 0) { throw "acceptance checks failed" }
}
if ($LinkCheck) {
    & $py -m sphinx -b linkcheck docs _build\linkcheck
    if ($LASTEXITCODE -ne 0) { throw "link check found broken links (see _build\linkcheck\output.txt)" }
}
Write-Host "Built: $PSScriptRoot\_build\html\index.html"
