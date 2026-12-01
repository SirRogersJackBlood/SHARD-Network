# SHARD proof-system benchmark: Stwo vs Plonky3 on this machine, at ~100 bits of conjectured
# security, proving hash permutations (the core workload of a shielded pool's Merkle proofs).
#
#   powershell -ExecutionPolicy Bypass -File tools\zkbench\run.ps1
#
# It clones the two pinned releases into $WorkDir, adds a small timing harness to Stwo's Blake
# example (tools\zkbench\stwo_blake_harness.rs), builds both in release mode for this CPU, and
# writes a summary plus full logs next to this script. Expect 15-30 minutes on a laptop; the
# first run downloads Stwo's pinned nightly Rust toolchain and both projects' dependencies.
param(
    [string] $WorkDir = (Join-Path $env:TEMP 'shard-zkbench'),
    [int[]]  $LogSizes = @(12, 14, 16),
    [switch] $SkipStwo   # keep the Stwo lines from the previous summary instead of re-running it
)
$ErrorActionPreference = 'Stop'
$here = $PSScriptRoot
$out = Join-Path $here 'results'
New-Item -ItemType Directory -Force $WorkDir, $out | Out-Null

$pins = @(
    @{ Name = 'stwo';    Url = 'https://github.com/starkware-libs/stwo.git'; Tag = 'v2.3.0'; Commit = '3e233e8fbb4cf2bedd33806960eb6980745f1b32' },
    @{ Name = 'plonky3'; Url = 'https://github.com/Plonky3/Plonky3.git';     Tag = 'v0.8.0'; Commit = 'a21e3ed42905040ad49c519e402f018381c12d0c' }
)
# Git writes warnings to stderr (for example about annotated tags). Windows PowerShell 5.1 turns
# any stderr line into an error, so native commands go through cmd.exe and are judged by exit code.
function Get-Head([string] $dir) {
    if (-not (Test-Path (Join-Path $dir '.git'))) { return '' }
    return (cmd /c "git -C `"$dir`" rev-parse HEAD 2>nul" | Out-String).Trim()
}
foreach ($p in $pins) {
    $dir = Join-Path $WorkDir $p.Name
    if ((Get-Head $dir) -ne $p.Commit) {
        if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }   # missing, partial or wrong version
        Write-Host "Cloning $($p.Name) $($p.Tag) ..."
        cmd /c "git clone -q --depth 1 --branch $($p.Tag) $($p.Url) `"$dir`" 2>nul"
        if ($LASTEXITCODE -ne 0) { throw "git clone of $($p.Name) failed (exit $LASTEXITCODE)" }
    }
    $head = Get-Head $dir
    if ($head -ne $p.Commit) { throw "$($p.Name) is at '$head', expected $($p.Commit) ($($p.Tag))." }
    Write-Host "$($p.Name) $($p.Tag) at $head (verified)"
}

# Add the harness once.
$air = Join-Path $WorkDir 'stwo\crates\examples\src\blake\air.rs'
if (-not (Select-String -Path $air -Pattern 'mod shard_bench' -Quiet)) {
    Add-Content -Path $air -Value ("`n" + (Get-Content -Raw (Join-Path $here 'stwo_blake_harness.rs')))
}

$env:RUSTFLAGS = '-C target-cpu=native'
$env:CARGO_TERM_COLOR = 'never'
$summary = Join-Path $out 'summary.txt'
$previousStwo = @()
if ($SkipStwo -and (Test-Path $summary)) { $previousStwo = Select-String -CaseSensitive -Path $summary -Pattern '^STWO ' | ForEach-Object { $_.Line } }
$cpu = (Get-CimInstance Win32_Processor | Select-Object -First 1).Name.Trim()
$ram = [math]::Round((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1GB, 1)
@(
    "SHARD zkbench $(Get-Date -Format s)",
    "CPU: $cpu   RAM: $ram GB   logical cores: $env:NUMBER_OF_PROCESSORS",
    "stwo $($pins[0].Tag) $($pins[0].Commit)   plonky3 $($pins[1].Tag) $($pins[1].Commit)",
    "RUSTFLAGS=$env:RUSTFLAGS",
    ''
) | Set-Content -Encoding utf8 $summary

if ($SkipStwo) {
    Write-Host 'Stwo: skipped, keeping previous results'
    $previousStwo | Add-Content -Encoding utf8 $summary
} else {
Write-Host 'Stwo: Blake2s (10 rounds per instance), Blake2s Merkle, 100-bit config ...'
Push-Location (Join-Path $WorkDir 'stwo')
try {
    $log = Join-Path $out 'stwo.log'
    cmd /c "cargo test --release -p stwo-examples --lib shard_bench_blake -- --ignored --nocapture > `"$log`" 2>&1"
    Select-String -Path $log -Pattern '^STWO' | ForEach-Object { $_.Line } | Add-Content -Encoding utf8 $summary
    if ($LASTEXITCODE -ne 0) { Add-Content $summary "STWO run failed; see $log" }
} finally { Pop-Location }
}

Write-Host 'Plonky3: Blake3 (7 rounds per permutation), Keccak-f Merkle, 100-bit example config ...'
Push-Location (Join-Path $WorkDir 'plonky3')
try {
    cmd /c "cargo build --release --example prove_prime_field_31 > `"$(Join-Path $out 'plonky3-build.log')`" 2>&1"
    # clap spells these values in kebab case with digits split off: radix-2-dit-parallel, blake-3-...
    foreach ($field in 'koala-bear', 'mersenne-31') {
        # Mersenne-31 proves through the circle STARK and needs no two-adic DFT choice.
        $dft = if ($field -eq 'koala-bear') { '--discrete-fourier-transform radix-2-dit-parallel' } else { '' }
        foreach ($n in $LogSizes) {
            $log = Join-Path $out "plonky3-$field-$n.log"
            $sw = [Diagnostics.Stopwatch]::StartNew()
            cmd /c "cargo run -q --release --example prove_prime_field_31 -- --field $field --objective blake-3-permutations --log-trace-length $n $dft --merkle-hash keccak-f > `"$log`" 2>&1"
            $sw.Stop()
            $m = Select-String -Path $log -Pattern 'Proof size: (\d+)' | Select-Object -First 1
            $size = if ($m) { $m.Matches[0].Groups[1].Value } else { 'n/a' }
            if (-not $m) { Write-Host "  $field log_n=$n did not report a proof size; first lines of ${log}:"; Get-Content $log -TotalCount 5 }
            $ok = Select-String -Path $log -Pattern 'Proof Verified Successfully' -Quiet
            $spans = (Select-String -Path $log -Pattern '(^|\s)(prove|verify)\s' | ForEach-Object { $_.Line.Trim() }) -join ' | '
            Add-Content -Encoding utf8 $summary ("PLONKY3 $field blake3 log_n=$n permutations=$([math]::Pow(2,$n)) rounds=$([math]::Pow(2,$n)*7) " +
                "wall_ms=$($sw.ElapsedMilliseconds) proof_bytes=$size verified=$ok spans: $spans")
        }
    }
} finally { Pop-Location }

Write-Host "Done. Summary: $summary"
Get-Content $summary
