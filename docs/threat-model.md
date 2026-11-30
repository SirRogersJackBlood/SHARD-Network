# Threat model

SHARD assumes **every node operator can read their own machine's memory**. The design keeps
users private anyway, because no single machine ever holds a usable key.

## Adversaries

| Adversary | Capabilities assumed | Primary defence |
|---|---|---|
| **The node owner** | Full root access, a debugger, a hypervisor, RAM dumps, bus probes and fault injection on their own hardware. | Threshold keys: one machine holds one share, which is useless alone. |
| **Colluding owners** | Up to *t − 1* of *n* key holders working together and pooling everything they hold. | Threshold *t* chosen so that *t − 1* shares reveal nothing; proactive resharing makes old shares worthless. |
| **Sybil operators** | One person running many fake nodes (VMs, virtual TPMs, cloud instances) or buying many real TPMs to cross a threshold. | Vendor-rooted EK check rejects virtual TPMs; one identity per EK; stake per EK; random committee selection. |
| **Network attackers** | Eavesdropping, message tampering, replay, and eclipse attacks that isolate a node from honest peers. | Post-quantum hybrid authenticated transport; signed messages; diverse peer selection. |
| **AI-assisted attackers** | Fast, automated review of all public code for exploitable bugs, at a scale no human team matches. | Small trusted codebase, fuzzing, audits, and a bug bounty from launch. |
| **Future quantum attackers** | "Harvest now, decrypt later" against recorded traffic today; forged classical signatures later. | ML-KEM hybrid key exchange now; SLH-DSA / ML-DSA for long-lived signatures. |

### Out of scope (stated so nobody assumes otherwise)

- An adversary controlling **t or more** key holders in the same committee at the same time.
  The threshold is the security bound; the design aims to make reaching it expensive, not
  impossible.
- Compromise of a **user's own device** or wallet.
- Bugs in **other chains** connected to SHARD through the bridge.

## Design principles

1. **No single shared secret.** Every long-lived key is split t-of-n, so one compromised node
   exposes one share.
2. **Hardware is the gatekeeper, not the vault.** TPM 2.0 proves real hardware, one identity per
   machine and an untampered boot. It never guards plaintext.
3. **Consumer hardware only.** Laptops and desktops with TPM 2.0. No server-CPU or enclave
   requirement.
4. **Post-quantum by default.** Long-term identities and signatures use NIST post-quantum
   standards (FIPS 204, FIPS 205); key exchange uses ML-KEM (FIPS 203) in a hybrid.
5. **Standards on the security path.** Only reviewed, standard primitives protect user data.
   Unreviewed project primitives run outside it until they pass review
   ({doc}`crypto-register`).
6. **Expect churn.** Laptops sleep and go offline, so committees rotate and key shares are
   refreshed regularly.
7. **Small surface.** Few bridges, a small trusted codebase, and reproducible builds.

## Decision status

<span class="status-decided">Decided</span> The node owner is fully adversarial toward their own
machine. No part of user privacy depends on a node keeping its memory secret.

<span class="status-open">Open</span> The values of *t* and *n* per committee. They depend on
measured laptop uptime from the Phase 1 prototypes ({doc}`roadmap`).

<span class="status-trigger">Would change if</span> a reviewed, consumer-grade confidential
computing feature appeared that resists physical attacks. Even then it would be added as defence
in depth, never as the only protection.
