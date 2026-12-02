# Cryptography register

Everything that protects user data is a published standard or standard math. A primitive is
**on the security path** if breaking it could expose user data, forge an identity or let a
machine join that should not.

E46 contributes its post-quantum key path and its GF(2⁸) code. Its unreviewed primitives stay
off the security path.

## Register

| Job | Primitive | Standard | Security path | Review status | Source |
|---|---|---|---|---|---|
| Note encryption (Blackfrost Reserve) | ML-KEM-768 + X25519 combined with SHAKE256, then AES-256-GCM | [FIPS 203](https://csrc.nist.gov/pubs/fips/203/final), [RFC 7748](https://www.rfc-editor.org/rfc/rfc7748), [FIPS 197](https://csrc.nist.gov/pubs/fips/197/final) and [SP 800-38D](https://csrc.nist.gov/pubs/sp/800/38/d/final) | Yes | Standard parts; the combiner needs review ({doc}`private-transfers`) | New |
| Node and user signatures | SLH-DSA-SHAKE-128s | [FIPS 205](https://csrc.nist.gov/pubs/fips/205/final) | Yes | Standard, post-quantum | Reuse E46 profile |
| Signatures where size matters | ML-DSA-44 (to evaluate) | [FIPS 204](https://csrc.nist.gov/pubs/fips/204/final) | Yes | Standard, post-quantum | New |
| Key derivation | KMAC256, label `SHRD-key v1` | [SP 800-185](https://csrc.nist.gov/pubs/sp/800/185/final) | Yes | Standard | Reuse E46 rule, new label |
| Hashing, IDs, Merkle roots | SHAKE256 | [FIPS 202](https://csrc.nist.gov/pubs/fips/202/final) | Yes | Standard | Already used for E46 block IDs |
| Key exchange | ML-KEM-768 | [FIPS 203](https://csrc.nist.gov/pubs/fips/203/final) | Yes | Standard, post-quantum | New |
| Key exchange (classical half) | X25519 | [RFC 7748](https://www.rfc-editor.org/rfc/rfc7748) | Yes | Standard | New |
| Encrypted transport | TLS 1.3 with hybrid group X25519MLKEM768 | [RFC 8446](https://www.rfc-editor.org/rfc/rfc8446); hybrid group per [RFC 10024](https://www.rfc-editor.org/rfc/rfc10024) | Yes | Standard (RFC 10024 is a Proposed Standard, Aug 2026) | New |
| Threshold sharing of byte secrets | Shamir over GF(2⁸), with DKG and proactive resharing | [Shamir 1979](https://doi.org/10.1145/359168.359176); field polynomial fixed in the SHARD spec | Yes | Standard math; implementation needs review | Extend RedTail-X GF(256) code |
| Private state and transactions | Stwo (Circle STARK over Mersenne-31, [eprint 2026/532](https://eprint.iacr.org/2026/532)) | No STARK standard exists; commitments use Blake2s per [RFC 7693](https://www.rfc-editor.org/rfc/rfc7693) | Yes | Chosen on benchmark ({doc}`zk-layer`); Stwo 2.3.0 has no hiding mode, so the spend circuit adds its own (random padding rows), which needs external review before it protects privacy; parameters for a proven-security target and an audit of the prover code still to do | New |
| Note commitments, nullifiers and the note tree inside proofs | Poseidon2 over Mersenne-31, width 16, with Plonky3's published round constants ([eprint 2023/323](https://eprint.iacr.org/2023/323)) | Poseidon2 has no standard | Not yet: devnet only, until it passes the promotion process below | Chosen for the spend circuit ({doc}`zk-layer`); test vectors agree across Plonky3, the Rust circuit and the Go node; external review still needed | New |
| Compute on shared encrypted state | Threshold FHE (TFHE / CKKS family) | No threshold-FHE standard yet; parameters per the [HomomorphicEncryption.org security standard](https://homomorphicencryption.org/standard/) | Yes (once chosen) | To evaluate; speed is the risk | New |
| Hardware attestation | TPM 2.0 quotes (ECC P-256 AK) | [TCG TPM 2.0 Library](https://trustedcomputinggroup.org/resources/documents/tpm-library-specification) | Yes (membership only) | Standard | New |
| Anonymous attestation | TPM 2.0 ECDAA | [TCG TPM 2.0 Library](https://trustedcomputinggroup.org/resources/documents/tpm-library-specification) | Yes (membership only) | Standard; to evaluate | New |
| Data availability | RedTail-X 4+2 Cauchy Reed-Solomon over GF(2⁸) (`0x11D`), SHAKE256 chunk Merkle roots | Reed-Solomon (standard math); hashing per [FIPS 202](https://csrc.nist.gov/pubs/fips/202/final) | No (availability only) | Implemented and tested against an independent reference ({doc}`data-availability`) | Fresh SHARD implementation, `node/redtailx` |
| Proof-of-work at most | Refracting Light v3 | None | **Not on the security path** | Unreviewed project primitive | E46 |
| Wallet storage | QTL time-lock | None | **Not on the security path** | Unreviewed project primitive | E46 |

The register is the single source of truth. A primitive moves to "Yes" only through the
promotion process below.

## Kept off the security path until reviewed

**Refracting Light v3: not on the security path.** Its 128-bit output gives about 2⁶⁴ classical
collision resistance and roughly 2⁴³ against a quantum collision-finding attacker (cube-root
scaling). That is acceptable for proof-of-work at most, not for IDs, commitments or Merkle roots,
which use SHAKE256.

**QTL: not on the security path.** If its delay uses repeated squaring modulo an RSA-style
number, a quantum computer can factor the modulus and skip the delay. QTL stays a wallet-storage
convenience feature and never protects network secrets.

**RedTail-X parity as secrecy: never.** Parity shares are linear combinations of the data and
leak it. RedTail-X is used for availability only; secrecy comes from Shamir shares.

## Promotion process

A primitive moves onto the security path only when all of these are true:

1. A written specification is published in this repository.
2. At least one external review by cryptographers not paid by the project is published.
3. Test vectors exist and two independent implementations agree on them.
4. The register row, the {doc}`known-limits` page and this page are updated in the same change.

## Implementation work that pays off

- AVX2 / AVX-512 NTT kernels for ML-KEM, ML-DSA and lattice FHE.
- AES-NI and SHA extensions where standards allow them.
- GPU proving for the STARK prover.
- Constant-time C++ audited for timing leaks, with tooling that checks secret-dependent branches
  and memory access.

## Decision status

<span class="status-decided">Decided</span> Only primitives with a published standard, or
standard math with a reviewed implementation, sit on the security path. Refracting Light and QTL
are not on the security path.

<span class="status-open">Open</span> A zero-knowledge mode for the proof system, external review of Poseidon2, the FHE scheme, and the post-quantum
verifiable secret sharing used in DKG. Each gets a standard reference in this table when chosen.

<span class="status-trigger">Would change if</span> a standard on this page is withdrawn or
broken, or a project primitive completes the promotion process above.
