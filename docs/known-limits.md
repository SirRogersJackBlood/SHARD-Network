# Known limits

TPM 2.0 on consumer hardware does not stop a determined owner with physical access. SHARD is
designed so that this is survivable: breaking one machine exposes one key share, and one share
reveals nothing. This page lists the known attacks plainly.

## Attacks on the hardware layer

| Attack | Applies to | What the attacker gets | Mitigation in SHARD |
|---|---|---|---|
| LPC/SPI bus sniffing | Discrete TPM chips | Secrets unsealed over the bus, including that node's sealed share | Firmware TPMs preferred. Only one key share is exposed. |
| Bus interposer that forges measurements ([TPM Genie](https://github.com/nccgroup/TPMGenie)) | Discrete TPM chips | A valid quote for a boot that did not happen, so a modified OS passes attestation | Only one key share is exposed. Discrete TPMs may need extra stake (open decision). |
| Timing leak in TPM ECDSA signing ([TPM-FAIL](https://tpm.fail), 2019) | Unpatched Intel PTT and some discrete chips | The AK's private key, if it is ECDSA, so quotes can be forged | RSA AKs required for every Intel PTT and STMicroelectronics TPM, the vendor taken from the EK chain; vulnerable-firmware list; firmware version recorded at enrollment. |
| Weak RSA key generation ([ROCA, CVE-2017-15361](https://nvd.nist.gov/vuln/detail/CVE-2017-15361)) | Some Infineon TPMs | The EK's private key, computed from its public key, so that chip's identity can be cloned | The verifier tests every RSA EK for the ROCA fingerprint and refuses matches. |
| Voltage fault injection ([faulTPM, 2023](https://arxiv.org/abs/2304.14717)) | AMD fTPM | Extraction of fTPM internal state and sealed data | Only one key share is exposed. Slash and blacklist on detection. |
| Relay of TPM challenges to a clean machine | Any TPM | A modified node answers quotes by forwarding them to an honest machine it controls | Frequent fresh quotes, stake at risk, one identity per EK. |
| Runtime tampering after boot (kernel exploit, DMA) | Any node | Code execution on a node that attested cleanly | IMA or a locked image with no writable code paths. Threshold crypto limits the damage. |
| Reading memory of a running node | Any node | Everything that node holds in RAM | Assumed by the threat model. One node holds one share. |

## Limits of the design itself

| Limit | Why it exists | What bounds it |
|---|---|---|
| *t* colluding members of one committee within one epoch can use a threshold key | That is what a threshold means | Random committee selection, stake per EK, proactive resharing every epoch |
| Buying many real TPMs is cheaper than buying servers | Consumer hardware is the point of the design | Stake per EK, slashing, per-issuer rate limits under ECDAA |
| TPM quotes are classical (ECC) signatures | TPM 2.0 has no post-quantum signing algorithm today | Quotes are fresh-nonce and checked within the epoch; the persistent identity is SLH-DSA |
| Vendor EK roots are trusted for membership | No other root of hardware identity exists on consumer machines | Allowlist is governed data; a leaked vendor root is removed |
| Threshold FHE may be too slow on laptops | FHE is computationally heavy | Phase 1 benchmark gate; ZK-only fallback |
| Spend proofs' hiding is not yet reviewed | Stwo 2.3.0 has no hiding mode, so the spend circuit hides its witness with random padding rows, a candidate argued in this project ({doc}`zk-layer`) | Devnet only: no transfer of value relies on it. External review of the hiding argument is required before the testnet calls transfers private |
| Metadata (timing, who talks to whom) is not hidden by ZK or FHE | Those tools protect content, not traffic patterns | Application-level mixing; future work |

## What SHARD does not claim

- It does not claim that TPM sealing keeps a secret from the machine's owner.
- It does not claim resistance to an adversary holding *t* or more shares at once.
- It does not claim that project primitives (Refracting Light, QTL) are secure; they are
  **not on the security path** ({doc}`crypto-register`).

## Decision status

<span class="status-decided">Decided</span> Every attack on this page is assumed possible. User
privacy must survive each one because a single machine holds at most one share.

<span class="status-open">Open</span> Whether discrete TPMs need extra stake, and the detection
rules that trigger slashing for fault-injection or relay attacks.

<span class="status-trigger">Would change if</span> an attack is found that lets one machine
obtain more than one share, or lets one party enrol many identities cheaply. Either would be a
design bug, fixed in the spec before anything else ships.
