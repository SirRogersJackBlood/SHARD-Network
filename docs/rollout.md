# Release and rollout

How SHARD gets from a design to a public testnet, what is built today, and how every release is
produced and published.

## Where things stand

| Part | Status |
|---|---|
| Specification (this site) | **Done (draft).** Reproducible build, acceptance checks |
| Hardware check: TPM enrollment, EK chain, identity binding | **Prototype works.** Tested on one Intel PTT laptop; `node/` |
| Vendor root list (AMD, Infineon, Intel, Nuvoton, STMicro) | **Imported** from Microsoft's signed bundle; needs review and trimming |
| Release pipeline and installers | **Built and tested locally.** Not yet published |
| Public website: mountain landing page plus hosted developer docs | **Built.** Publishes to GitHub Pages on every push to `main` once Pages is enabled |
| Node software: `shard-node` (enroll, epoch quotes) and a devnet `shard-verifier` | **Built** (`node/`); devnet only, see {doc}`node-software` |
| Node OS image (signed boot image, sealing to PCR policy) | Not started |
| Threshold keys: key generation, signing, resharing | Not started. Post-quantum verifiable sharing still to choose |
| RedTail-X erasure coding for data availability | **Built** (`node/redtailx`, `shard-rtx`); tested against an independent reference; shard placement not built ({doc}`data-availability`) |
| Blackfrost Reserve private transfers: pool, note encryption, batching, wallet, app page, spend proofs, caches | **Built for the devnet** (`node/blackfrost`, `shard-blackfrost`, `zk/spend-circuit`, Blackfrost tab); every transfer carries a Stwo proof, sound, with hiding not yet reviewed ({doc}`zk-layer`) |
| Zero-knowledge proofs (owned state) | **Proof system chosen: Stwo**, after a laptop benchmark against Plonky3 (`tools/zkbench/`, {doc}`zk-layer`). **Spend circuit built** (`zk/spend-circuit`): sound, with a candidate zero-knowledge mode (random padding rows) awaiting external review |
| Threshold FHE (shared state) | Not started. Not benchmarked on laptops |
| Network transport (ML-KEM hybrid TLS, peer selection) | Not started |
| Committees, randomness beacon, epochs | Not started |
| SHARD L1 chain: consensus, EVM execution, light-client bridge | **Local testnet running** (`chain/`, `shardd`): a fork of Cosmos EVM with CometBFT consensus and a full EVM; four validators on one computer, example contracts deployed and tested ({doc}`chain`, {doc}`developers`). Attested validators, Blackfrost and the Glacier rule not yet in the chain; no bridge |
| Platform app: node operator console | **Built against a mock API** (`app/`, served at `/app/`); goes live when the testnet API exists |
| Node incentives, staking and slashing | **Mechanism drafted** ({doc}`node-incentives`); every parameter open |
| SHRD token design | **Drafted** ({doc}`token`); supply rules simulated on the site's Economics page, with the Glacier rule preferred; every number open; legal review not started |
| External cryptography review, audits, bug bounty | Not started |
| Open-source licence and public repository | **Done.** Apache-2.0; github.com/SirRogersJackBlood/SHARD-Network |
| Release signing key and download host | Not chosen |

## Rollout stages

Each stage has an entry and exit gate. A stage starts only when the previous gate passes.
These map onto the {doc}`roadmap` phases.

### Stage A · Hardware survey (Phase 1, now)

Volunteers run the {doc}`hardware test <test-your-hardware>` and share reports.

- **Entry:** release signing key created; first signed release published.
- **Exit:** passing reports from every allowlisted vendor, including at least one Pluton
  laptop, one discrete TPM and one Linux machine; the vendor root list reviewed and trimmed;
  every failure category understood and documented.

### Stage B · Node alpha (Phase 1)

A closed group runs the SHARD node image from USB on their own laptops.

- **Entry:** reproducible node image; enrollment over the network to a test verifier;
  per-epoch quotes.
- **Exit:** measured uptime and churn; threshold key generation and resharing working across
  real laptops; proof system and FHE scheme chosen from benchmarks (or ZK-only for version 1);
  external reviewer has read the cryptography register.

### Stage C · Public testnet (Phase 3)

Anyone can run a node. Nothing of value is at stake.

- **Entry:** Phase 2 gate passed (funding model, legal review, governance chosen); audits of
  node, privacy layer and any bridge scheduled; bug bounty open from day one.
- **Exit:** audit findings fixed or listed in {doc}`known-limits`; name trademark check done.

### Stage D · Launch decision (Phase 4)

Only if every earlier gate passed. No date is set.

## How a release is made

The same process applies to the hardware test now and to node software later.

1. **Version.** Semantic versions (`0.1.0`). Test builds carry a suffix (`0.1.0-rc1`).
2. **Build reproducibly.** `python release/build_release.py --version X --base-url URL --sign-key KEY
   --verify-repro` builds Windows and Linux binaries with fixed flags, packs archives with fixed
   timestamps, writes `SHA256SUMS` and `BUILDINFO`, and fails if a second build differs.
3. **Sign.** `SHA256SUMS` is signed with the SHARD release key (`ssh-keygen -Y sign`, namespace
   `shard-release`). The public key is published on this site and baked into the installers.
   The private key is kept offline by at least two maintainers.
4. **Independent rebuild.** A second maintainer rebuilds from the tag and confirms identical
   hashes before publishing.
5. **Publish.** Upload all files to the release page and link it from {doc}`test-your-hardware`.
6. **Announce** in plain English: what changed, what to test, known issues.

**Withdrawing a release.** Mark it withdrawn on the release page and on this site, publish a
fixed version, and say why. A compromised signing key is replaced, the new key is announced
through every channel, and every release signed with the old key is re-signed or withdrawn.
