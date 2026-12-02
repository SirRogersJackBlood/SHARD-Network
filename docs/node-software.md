# Run a node

The SHARD node software is in `node/` in the repository, plus the transfer prover in
`zk/spend-circuit/`:

| Program | Who runs it | What it does |
|---|---|---|
| `shard-node` | Every operator | Enrolls the machine's TPM once, then answers one TPM challenge per epoch |
| `shard-blackfrost` | Anyone trying Blackfrost Reserve on a devnet | Command-line private-transfer wallet, including caches ({doc}`private-transfers`, {doc}`caches`) |
| `shard-spend` | Anyone sending private transfers, and whoever runs a test network | Proves each private transfer on the sender's machine and verifies it at the pool ({doc}`zk-layer`). Rust; build with `cargo build --release` |
| `shard-verifier` | Whoever runs a test network | Checks enrollments and epoch quotes, tracks uptime and the Relay tier, and serves the {doc}`operator API <operator-api>` and the validator-pool list |

:::{important}
**Devnet only.** No public network exists. `shard-verifier` runs a local development network
("devnet") for testing the node software end to end. It has no token, no stake and no chain.
:::

## Try it on one computer

You need TPM 2.0 and, on Windows, an elevated PowerShell for the one-time enrollment.

```sh
# 1. Start a devnet verifier (60-second epochs, Relay after 30 epochs at 95% uptime)
cd node
go build -o . ./cmd/...
./shard-verifier -epoch 60 -relay-window 30

# 2. In an elevated PowerShell (or with sudo on Linux): enroll once
./shard-node enroll -verifier http://127.0.0.1:8080 -operator 0xYourEvmAddress -name my-laptop

# 3. In a normal shell: answer every epoch's challenge
./shard-node run
```

Then open the operator console with `?api=http://127.0.0.1:8080` added to its address, and
connect the wallet you named as operator. The validator pool page accepts the same `?api=`
parameter.

## Run it as a service

- **Linux:** `sudo sh scripts/install-node.sh <verifier-url> <operator-address> [name]` copies
  the binary, creates a `shard-node` system user in the `tss` group, enrolls, and installs the
  hardened `shard-node.service` unit.
- **Windows:** from an elevated PowerShell,
  `powershell -ExecutionPolicy Bypass -File scripts\install-node.ps1 -Verifier URL -Operator 0x...`
  enrolls and registers a logon task that runs `shard-node run` as you, without elevation.

A node that is offline (asleep, no network) simply misses those epochs. It earns nothing for
them and is never penalised for downtime ({doc}`node-incentives`).

## Protocol

| Step | Request | What the verifier checks |
|---|---|---|
| Enroll, part 1 | `POST /v1/enroll/start` with the operator address, EK certificate, EK public key, attestation-key parameters and TPM vendor | Vendor allowlist; EK certificate chains to a vendor root, matches the EK, and is not a ROCA-weak key; the vendor the TPM reports matches the vendor whose root the EK chains to; the TPM is not already enrolled; ECC attestation keys refused for Intel and STMicroelectronics TPMs (TPM-FAIL), whatever the OS reports. Returns an activation credential and a nonce |
| Enroll, part 2 | `POST /v1/enroll/finish` with the activated secret, identity public key, quote and proof-of-possession signature | The credential was activated by the TPM that owns the EK; the quote binds `SHAKE256("SHRD-bind v1" ‖ nonce ‖ identity key)`; the SLH-DSA proof of possession; one node per TPM |
| Each epoch | `GET /v1/epoch`, then `POST /v1/nodes/{id}/quote` | The quote is for the current epoch and binds `SHAKE256("SHRD-epoch v1" ‖ epoch ‖ nonce ‖ identity key)`, signed by the node's own attestation key |

Node IDs are the first 16 hex characters of `SHAKE256(identity public key)`; they never
identify the TPM.

## Security notes

- **Epoch nonces.** The devnet derives each epoch's nonce from a secret only the verifier holds,
  so nodes cannot answer in advance. A real network replaces this with a public randomness
  beacon that no single party controls.
- **Identity seed at rest.** On Windows it is encrypted with DPAPI for the operator's account.
  On Linux it is a root-only file. In both cases the SHARD node image will instead seal it to the
  TPM's PCR policy ({doc}`node-os-attestation`).
- **Attestation key.** On Windows it lives in the operator's own key store, which is why the
  node runs as that user rather than as a system service.
- **Image policy.** Devnet nodes run on a general-purpose OS, so the verifier does not check PCRs
  against a published image; the console says so rather than showing a pass.
- **Vendor from the chain.** A TPM reports its own vendor ID, which is not authenticated. The
  verifier takes the vendor from the folder of the root certificate the EK chains to
  (`node/roots/INTC/...`) and refuses a mismatch, so a TPM cannot enroll under another vendor's
  label.
- **TPM-FAIL without trusting the applicant.** Firmware versions cannot be authenticated at
  enrollment, so ECC attestation keys are refused for every Intel PTT and STMicroelectronics
  TPM, the two vendors with TPM-FAIL firmware. The enrollment tools always use RSA.
- **Devnet value is not real.** Devnet deposits are not backed by any transfer and withdrawals
  pay nothing. Before anything of value, deposits and withdrawals must be chain transfers that the
  Blackfrost module checks ({doc}`chain`).
- **Single verifier.** The devnet trusts one verifier process. On the real network, enrollment
  and epoch checks are chain state that every validator verifies.

## Decision status

<span class="status-decided">Decided</span> Enrollment and epoch quotes as described above; node
IDs derived from the identity key; nodes run unprivileged after a one-time privileged
enrollment; downtime is never penalised.

<span class="status-open">Open</span> The randomness beacon design; how enrollment moves into
chain state; the Linux sealing path for the identity seed; whether nodes may run as VM guests
with TPM passthrough.

<span class="status-trigger">Would change if</span> TPM quote latency on some laptops is too
slow for the epoch window, or Windows changes how standard users may use attestation keys.
