# SHARD node software

| Program | Purpose |
|---|---|
| `cmd/shard-enroll` | One-off hardware test for volunteers (below) |
| `cmd/shard-node` | The node: `enroll` once, then `run` answers one TPM challenge per epoch; `status`, `remove` |
| `cmd/shard-verifier` | Local devnet verifier: enrollment, epoch challenges, uptime and Relay tier, operator API |
| `cmd/shard-blackfrost` and `blackfrost/` | Blackfrost Reserve private transfers: shielded pool, note encryption, epoch batching, wallet (`docs/private-transfers.md`) |
| `cmd/shard-rtx` and `redtailx/` | RedTail-X 4+2 erasure coding with Merkle storage proofs (`docs/data-availability.md`) |

How to run a node and a devnet: see *Run a node* on the docs site (`docs/node-software.md`).
Install scripts are in `scripts/`.

## shard-enroll: TPM enrollment check

Runs the SHARD node enrollment flow from `docs/node-hardware.md` against this machine's real
TPM 2.0, with the node and the verifier in one process, and writes a shareable JSON report.

| Step | What runs | Code |
|---|---|---|
| 1 | Create a restricted, non-exportable attestation key (AK) | go-attestation |
| 2 | Verifier: `MakeCredential` to the EK; node: `ActivateCredential` | `verifier.Challenge`, go-attestation |
| 3 | EK certificate chains to an allowlisted vendor root, certifies the TPM's EK, and the EK is not a weak ROCA key | `verifier.CheckEKCertificate` |
| 4 | SLH-DSA-SHAKE-128s identity from KMAC256; TPM quote over `SHAKE256("SHRD-bind v1" ‖ nonce ‖ pk)`; SLH-DSA proof of possession | `identity`, `verifier.CheckQuote` |
| 5 | One identity per EK | `verifier.Register` |

Nothing permanent is changed: the AK is deleted on exit, and the identity seed is random and
held only in memory. The report contains no EK public key or serial number unless
`-include-ek-fingerprint` is passed.

## Run

```powershell
go build -o shard-enroll.exe ./cmd/shard-enroll
.\shard-enroll.exe -out report.json
```

Flags: `-roots DIR` (vendor root and intermediate certificates, default `roots/`),
`-allowlist FILE`, `-pcrs` (include SHA-256 PCRs 0–23), `-fetch-ek-cert` (fetch a missing
EK certificate from Intel/AMD; sends a hash of the EK to the vendor), `-include-ek-fingerprint`.

Exit code 0 means the machine would enroll; 1 means it would not, with reasons in the report.

**On Windows, run it from an elevated PowerShell.** Windows only lets administrators use the
EK, so credential activation fails for standard users (see results below). Every other step
works without elevation.

`go run ./cmd/import-roots` refreshes `roots/` from Microsoft's TrustedTpm.cab; see
`roots/README.md`.

## Tests

```powershell
go test ./...
```

- `internal/kmac`: KMAC256 against the NIST SP 800-185 samples #4–#6.
- `internal/identity`: deterministic derivation, domain separation, binding, proof of possession.
- `internal/verifier`: EK chain verification with a synthetic vendor PKI (critical SAN, empty
  subject), wrong root, wrong key, vendor allowlist, one identity per EK, and the ROCA
  fingerprint (synthetic ROCA-structured moduli flagged, random RSA-2048 keys not).

## First result: ASUS UX370UAR, Intel PTT (2026-11-30)

| Check | Result |
|---|---|
| TPM | Intel PTT (`INTC`), firmware 11.8.50.3399, SHA-1 and SHA-256 banks |
| EK | RSA-2048; certificate supplied by Windows, issued by *TPM EK intermediate for SPTH_EPID_PROD_RK_0* |
| EK chain | Verified to Intel's *TPM EK root cert signing* root, and the certificate certifies the EK the TPM stack reports |
| 1 AK creation | OK, RSA-2048, ~1.0–1.3 s, no elevation needed |
| 2 Credential activation | **OK when elevated** (~1 s). As a standard user it fails: the provider returns `TPM_RC_SIZE` (0x80280095), and sending the command directly through TBS is blocked (0x80280400). |
| 4 Quote binding the identity | OK, ~0.3 s; verifier accepts the signature, nonce binding and PCR digest |
| SLH-DSA-SHAKE-128s | keygen ~170–190 ms, sign ~1.4 s (7,856 B), verify ~1.6 ms (mean of 20) |
| 5 One identity per EK | OK |
| Windows assessment | Firmware vulnerable to TPM-FAIL (ADV190024, ECDSA timing leak) |
| **Verdict (elevated)** | **Would enroll** |

What this changes in the spec:

- **AK algorithm:** this TPM's firmware leaks ECDSA keys through timing, so an ECC AK must be
  refused on known-vulnerable firmware. RSA-2048 AKs are the safe default here.
- **SLH-DSA signing takes over a second** on a 2017 laptop CPU. That is fine for enrollment and
  per-epoch duties, but it supports using ML-DSA for frequent gossip signatures.
- **Windows needs administrator rights for activation.** That is fine for data collection.
  Real nodes run the SHARD Linux image as root against `/dev/tpmrm0`.

## Known gaps

- `roots/` trusts everything Microsoft's bundle lists for the five vendors (26 roots, 304
  intermediates), including old and expired CAs. A tighter, reviewed list is a Phase 1 task.
- Only an Intel PTT machine has been tested. The other vendors' roots are loaded but unexercised.
- No PCR policy is enforced: on a general-purpose OS the PCRs describe that OS, not a SHARD
  image. Sealing to a signed PCR policy belongs to the node-image prototype.
- The `tpmtool` vulnerability check is Windows-only and parses English output.
- Node and verifier run in one process; the network protocol between them is not built yet.
- The EK registry is in memory only.

## Releases

`release/build_release.py` builds signed, reproducible Windows and Linux archives plus
installers (`install.ps1`, `install.sh`) that verify the signature and SHA-256 before
installing. The process and gates are on the site's *Release and rollout* page; the tester
instructions are on *Test your hardware*.
