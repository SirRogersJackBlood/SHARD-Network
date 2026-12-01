# Privacy layer

This layer is why users stay private. It uses three tools, each for a different job.

| Tool | Protects | Who sees plaintext | Main cost |
|---|---|---|---|
| **Zero-knowledge proofs** | State one user owns (balances, notes, private inputs) | Only the owner | Proving time on the client; proof size |
| **Threshold keys** | Long-lived network keys (decryption keys, FHE keys, signing roots) | Nobody; the key never exists in one place | Interaction between committee members; churn handling |
| **Threshold FHE** | State many users share (order books, auctions, pooled data) | Nobody until *t* members jointly decrypt an approved output | Computation speed: the biggest risk in the design |

## Zero-knowledge proofs (owned state)

A user proves a statement about their private state ("I have enough balance", "this note is
unspent") without revealing it. Nodes only verify proofs, so they never see the data.

- **Candidate:** a STARK-family proof system. STARKs rely only on hash functions, which makes
  them the post-quantum candidate.
- **Cost:** STARK proofs are larger than pairing-based SNARK proofs (tens to hundreds of
  kilobytes) and verification is heavier. Proof size matters because proofs are stored on the SHARD chain.
- **Choice:** Stwo, chosen after benchmarking it against Plonky3; see {doc}`zk-layer`.

## Threshold keys (no single holder)

Every long-lived key is split t-of-n across a committee. *t* members must cooperate to use it;
*t − 1* members learn nothing.

**Distributed key generation (DKG).** The committee creates the key jointly, so it is never
assembled anywhere, not even at setup. Each member deals a sharing of a random contribution and
the key is the sum. Dealers must commit to their sharings so that a cheating dealer is caught;
plain Shamir sharing is not verifiable on its own.

**Proactive resharing.** Each epoch, or whenever membership changes, the committee re-randomises
the shares and hands them to the next committee. The key stays the same; old shares become
useless. An attacker must therefore collect *t* shares **within one epoch**, not over the life of
the network. This is also how laptop churn is handled: offline members are dropped at the next
resharing and new members receive fresh shares.

**Field choice.**

- **Byte secrets** (symmetric seeds, sealing keys): Shamir sharing over GF(2⁸), byte by byte.
  This extends the RedTail-X GF(256) code from fixed parity coefficients to random polynomial
  coefficients. GF(2⁸) limits a committee to at most 255 members, which is enough.
- **Lattice keys** (threshold FHE, any threshold KEM): shares must live in the scheme's own ring
  (ℤ_q), so GF(2⁸) code does not apply there. The FHE library's threshold key generation is used
  instead.

:::{warning}
RedTail-X **parity** shares are not secret shares. Parity is a linear function of the data and
leaks it. Only Shamir shares with random coefficients hide the secret.
:::

## Threshold FHE (shared state)

Fully homomorphic encryption lets nodes compute on encrypted data. With a threshold key, no
single node can decrypt; *t* committee members jointly decrypt only outputs the contract allows.

- **Candidates:** the TFHE family (fast bootstrapping on booleans and small integers) and CKKS
  (approximate arithmetic on vectors).
- **Cost:** FHE is orders of magnitude slower than plaintext computation, and laptops are not
  servers. This is the largest risk in the design.
- **Fallback:** if Phase 1 benchmarks show it is impractical on laptops, v1 ships ZK-only and
  shared private state waits for a later version.
- **Decryption is a policy event.** Joint decryption releases information, so which outputs may be
  decrypted is part of each contract and is enforced by the committee, not by one node.

## What each tool does not protect

- ZK does not hide **that** a user acted, or metadata such as timing and transaction graph,
  unless the application adds mixing.
- Threshold keys fail if *t* members of one committee collude within an epoch.
- FHE protects data during computation; the decrypted output is public to whoever receives it.

## Decision status

<span class="status-decided">Decided</span> A mix: ZK for owned state, threshold FHE for shared
state, threshold keys with DKG and proactive resharing for every long-lived key.

<span class="status-open">Open</span> The proof system; the FHE scheme and library; the
verifiable secret sharing scheme used in DKG (it must be post-quantum, which rules out the
classic discrete-log commitments); resharing frequency.

<span class="status-trigger">Would change if</span> threshold FHE on laptops misses the Phase 1
benchmark targets (ZK-only v1), or a reviewed post-quantum verifiable secret sharing scheme is
not available (DKG design would need a different trust assumption, documented here first).
