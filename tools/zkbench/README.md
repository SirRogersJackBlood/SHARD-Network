# zkbench: choosing SHARD's STARK prover

Compares the two shortlisted provers on the same machine and the same kind of work, at the same
security target, so the choice in `docs/zk-layer.md` rests on measurements.

| | Stwo | Plonky3 |
|---|---|---|
| Version | v2.3.0 (commit `3e233e8f`) | v0.8.0 (commit `a21e3ed4`), includes the CVE-2026-46654 fix |
| Workload | Blake2s compressions (10 rounds each) | Blake3 permutations (7 rounds each), on KoalaBear and on Mersenne-31 (circle STARK) |
| Commitment hash | Blake2s | Keccak-f |
| Security | 100 bits conjectured: 10 bits grinding + blowup 2 × 90 queries | 100 bits conjectured (the example's built-in target), blowup 2 |
| Sizes | 2¹², 2¹⁴, 2¹⁶ instances | 2¹², 2¹⁴, 2¹⁶ permutations |

The workloads differ in round count, so compare **rounds proven per second**, proof size and
verification time, not raw instance counts.

Stwo's default `PcsConfig` gives only about 13 bits of security (a test setting). This harness
raises it to 100 bits; benchmarks quoted without stating the security level are not comparable.

## Run

```powershell
powershell -ExecutionPolicy Bypass -File tools\zkbench\run.ps1
```

Needs Rust (rustup), Git and the Visual Studio C++ build tools. The first run downloads Stwo's
pinned nightly toolchain and both projects' dependencies; allow 15–30 minutes. Results go to
`tools/zkbench/results/summary.txt` with full logs alongside (ignored by Git).
