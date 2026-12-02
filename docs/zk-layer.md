# ZK layer: choosing the proof system

Zero-knowledge proofs protect state that one user owns: a user proves "I own an unspent note
worth at least this much" without revealing which note or how much ({doc}`privacy-layer`).
Everything else in the ZK layer (shielded transfers, viewing keys, batched entry and exit) is
built on one proof system, so that choice comes first.

## Requirements

| Requirement | Why |
|---|---|
| **Post-quantum** | Hash-based proofs only. No final wrap into a pairing-based SNARK such as Groth16, which relies on elliptic curves |
| **Transparent** | No trusted setup ceremony |
| **Proves on a laptop** | Users prove their own transfers on ordinary computers |
| **Verifies in the chain** | Proofs are checked by a built-in module of the SHARD L1 ({doc}`open-decisions`), so verifier cost and proof size matter but on-chain EVM bytecode cost does not |
| **Standard hash for commitments** | The proof system's own Merkle commitments should use a standardised hash: Blake2s ([RFC 7693](https://www.rfc-editor.org/rfc/rfc7693)) or Keccak/SHA-3 ([FIPS 202](https://csrc.nist.gov/pubs/fips/202/final)) |
| **Open source, used in production, reviewed** | Principle 5 in {doc}`threat-model`: only reviewed components on the security path |

## Candidates

| Prover | Facts | Verdict |
|---|---|---|
| **Stwo** (S-two) | Circle STARK prover over the Mersenne-31 field, Apache-2.0; StarkWare reports it secures Starknet mainnet ([StarkWare](https://starkware.co/blog/s-two-2-0-0-prover-for-developers/)); whitepaper [eprint 2026/532](https://eprint.iacr.org/2026/532); its Cairo verifier was audited in 2025 ([zkSecurity](https://reports.zksecurity.xyz/reports/starkware-stwo-cairo.md)) | **Shortlist** |
| **Plonky3** | Modular STARK toolkit (several fields, including a circle STARK over Mersenne-31), MIT/Apache-2.0 ([GitHub](https://github.com/Plonky3/Plonky3)); audited by Least Authority in 2024 ([report](https://leastauthority.com/blog/audit-of-plonky3/)); a high-severity Fiat-Shamir binding flaw was fixed in June 2026 ([CVE-2026-46654](https://osv.dev/vulnerability/CVE-2026-46654)) | **Shortlist**, pinned to a fixed version |
| **Winterfell** | Its own README says it has not been audited and is not intended for production use ([GitHub](https://github.com/facebook/winterfell)) | Excluded |
| **RISC Zero** | General-purpose zkVM; its succinct STARK receipt is about 200 kB and is compressed into a Groth16 receipt ([RISC Zero docs](https://dev.risczero.com/api/recursion)), and that Groth16 step over BN254 depends on elliptic curves and so is not post-quantum ([security model](https://github.com/risc0/risc0/blob/main/website/api/security-model.md)) | Excluded as the base layer |

## The benchmark

Both shortlisted provers run on the same laptop, on the same kind of work, at the same
security level. The script and its pinned versions are in the repository
(`tools/zkbench/`), so anyone can repeat it.

- **Workload:** proving many hash computations, the core of a shielded pool, whose spends prove a
  path in a Merkle tree of notes. Stwo proves Blake2s (10 rounds per hash); Plonky3 proves Blake3
  (7 rounds per hash). Results are compared per round proven.
- **Security:** about 100 bits of conjectured security for both, at the same blowup factor.
  Stwo's default settings give only about 13 bits (a test configuration), so the benchmark sets
  its parameters explicitly. Benchmarks quoted without their security level are not comparable.
- **Measured:** proving time, verification time and proof size at 2¹², 2¹⁴ and 2¹⁶ hashes.

### Results

Measured 30 November 2026 on an Intel Core i7-8550U (2017 laptop CPU, 4 cores / 8 threads,
16 GB), Windows 11, both built with `-C target-cpu=native`. Stwo v2.3.0 and Plonky3 v0.8.0 at
the commits pinned in the script. Every proof verified.

| Prover | Hashes proven | Prove | Rounds per second | Proof size | Verify |
|---|---|---|---|---|---|
| Stwo, Blake2s | 4,096 | 8.3 s | 4,900 | 1.24 MB | 104 ms |
| | 16,384 | 16.5 s | 9,900 | 1.28 MB | 106 ms |
| | 65,536 | 53.5 s | **12,300** | 1.36 MB | 115 ms |
| Plonky3, KoalaBear, Blake3 | 4,096 | 4.6 s | 6,200 | 3.58 MB | 138 ms |
| | 16,384 | 18.8 s | 6,100 | 3.61 MB | 149 ms |
| | 65,536 | 76.2 s | 6,000 | 3.65 MB | 168 ms |
| Plonky3, Mersenne-31, Blake3 | 4,096 | 3.6 s | **8,000** | 3.59 MB | 279 ms |
| | 16,384 | 18.3 s | 6,300 | 3.65 MB | 335 ms |
| | 65,536 | 69.2 s | 6,600 | 3.72 MB | 373 ms |

What the numbers say:

- **At scale, Stwo is about twice as fast.** At 65,536 hashes it proves 12,300 rounds per second
  against Plonky3's 6,000–6,600, and its throughput keeps rising with size while Plonky3's stays
  flat.
- **Stwo's proofs are about 2.7× smaller** (1.24–1.36 MB against 3.6–3.7 MB) and verify faster
  (about 0.1 s, almost independent of how much was proven).
- **For small batches Plonky3 is faster.** At 4,096 hashes Plonky3 on Mersenne-31 took 3.6 s
  against Stwo's 8.3 s. Stwo's Blake example has a large fixed cost (its lookup tables are built
  for 2¹⁶ entries whatever the batch size), so this matters for a single user's transfer, which
  needs only tens to hundreds of hashes.
- **Proofs are large at this setting.** Both used the smallest blowup factor, which needs about
  90–100 queries for 100 bits. A larger blowup gives smaller proofs and slower proving; this is a
  parameter to tune.
- **Proven versus conjectured security.** Plonky3's own estimator reports that this configuration
  has **100 bits of conjectured security but only 59 bits of proven security**. Stwo's
  configuration is of the same kind. SHARD's parameters will be chosen so that the proven figure,
  not only the conjectured one, meets a stated target, and that will cost proof size.

The comparison is per round: Blake3's compression function is the Blake2s round repeated 7 times
instead of 10, so a round is comparable work in both. Raw logs are written by the script.

## Hashes inside the proofs

Two different hashes are involved, and only one of them has a standard today.

| Role | Choice | Status |
|---|---|---|
| The prover's own Merkle commitments | Blake2s (Stwo) or Keccak-f (Plonky3) | Standard hashes |
| Note commitments, nullifiers and the note tree, computed *inside* the proof | Poseidon2 over Mersenne-31, width 16 ([eprint 2023/323](https://eprint.iacr.org/2023/323)), with the round constants Plonky3 publishes ([source](https://github.com/Plonky3/Plonky3/blob/v0.8.0/mersenne-31/src/poseidon2.rs)) | **Chosen for the spend circuit, devnet only.** One Poseidon2 call costs one trace row, against dozens for Blake2s. Poseidon2 is widely studied but not standardised, so under principle 5 it needs external review before it protects real value ({doc}`crypto-register`) |

## The spend circuit

`zk/spend-circuit` is the first SHARD circuit: one proof per private transfer
({doc}`private-transfers`). It proves that:

- every spent note is in the note tree under the public anchor, at the position the prover
  claims;
- the spender knows the nullifier key behind each spent note's owner tag;
- each published nullifier is the one that note and key give;
- every new note's commitment is well formed, with a value below 2⁶⁰ base units;
- for each Blackfrost cache claimed, the prover knows the key behind its public tag
  ({doc}`caches`);
- value in equals value out, including the public deposit, withdrawal and fee.

**Hashes.** All four are built on the Poseidon2 permutation; a digest is 8 field elements
(248 bits), stored in 32 bytes.

| Hash | Definition |
|---|---|
| Owner tag | Poseidon2 of the nullifier key, tagged 1 |
| Note commitment | Sponge, tagged 2, over owner tag, ρ, r and the value in three 20-bit limbs |
| Nullifier | Sponge, tagged 3, over nullifier key, commitment and the note's tree position |
| Tree node | Poseidon2 of the two children |

The position in the nullifier means two notes with identical contents still have different
nullifiers, so a sender cannot plant a duplicate note that the recipient could only spend once.

**Layout.** Each trace row computes one Poseidon2 permutation. A spent note takes 40 rows (owner
tag, 4 for the commitment, 32 for the tree path, 3 for the nullifier) and a new note 4.
Preprocessed selector columns, rebuilt by the verifier from the public statement, wire the rows
together. Every constraint has degree 3 or less, because Stwo 2.3.0's commitment scheme does not
yet support higher degrees: the S-box x⁵ is split by committing x² and x³ as well.

**Binding.** The whole public statement and a digest of the rest of the transaction (withdrawal
recipient, ciphertexts, fee) go into the transcript before anything is committed. A valid proof
cannot be moved onto a changed transaction; a test changes the withdrawal recipient and checks
that the proof is refused.

**Measured** on the same laptop as the benchmark (Intel Core i7-8550U), median of 5 runs, at 100
bits of conjectured security (blowup 4, 40 queries, 20 bits of proof of work):

| Transaction | Trace rows | Prove | Verify | Proof size |
|---|---|---|---|---|
| Deposit (1 new note) | 256 | 0.58 s | 11 ms | 125 KB |
| 1 spent, 2 new | 256 | 0.60 s | 12 ms | 124 KB |
| 2 spent, 2 new | 512 | 0.62 s | 13 ms | 144 KB |
| 4 spent, 4 new | 512 | 0.59 s | 12 ms | 141 KB |

These include the random padding rows below; before hiding was added, the same transactions
proved in 0.44 to 0.57 s with 65 to 109 KB proofs.

Reproduce with `cargo run --release --bin shard-spend -- bench 5` in `zk/spend-circuit`. Proof
size is Stwo's binary size estimate; the JSON the devnet exchanges is about 2.5 times larger.

## Hiding the witness

Stwo 2.3.0 has no hiding mode ([source](https://github.com/starkware-libs/stwo/tree/v2.3.0)): a
proof opens trace values at the queried points. Plonky3 has a hiding scheme for its other fields
([source](https://github.com/Plonky3/Plonky3/blob/v0.8.0/fri/src/hiding_pcs.rs)) but not for
Mersenne-31. So the spend circuit hides its witness itself, with no change to Stwo.

1. **Random padding.** After the real rows, every main-trace column gets at least 192 rows of
   fresh, uniformly random values, drawn from the operating system's random source for each
   proof.
2. **No constraint on padding.** Every constraint is multiplied by a preprocessed *real-row*
   selector that the verifier rebuilds, so the prover cannot switch constraints off on real
   rows. To keep every constraint at degree 3 with the selector, each S-box commits x², x³ and
   x⁵.
3. **Counting.** A proof reveals, per column, at most 163 linear functionals of its values: 40
   queries, each opened at a point and its fold sibling and touched at the previous-row shift
   through the composition polynomial (4 × 40), two out-of-domain points, and one combination
   through FRI's last layer. With more independent uniform padding values than revealed
   functionals, the revealed evaluations are uniformly distributed whatever the real rows hold.
4. **Unopened values.** Each Merkle leaf hashes hundreds of column values at one point, each of
   them hidden by the padding, so leaf hashes reveal nothing useful.

:::{warning}
**Candidate, not yet reviewed.** This is a standard idea (trace randomisation by padding) applied
and argued in this project. Until an external cryptographer has checked the counting, the
independence of the padding, and the composition and FRI openings, treat devnet transfers as
**not private**. The proofs are sound either way: they cannot be forged.
:::

## Security level

- STARK security rests on hash functions and on the soundness of FRI. The 100-bit figures above
  are **conjectured** (they assume the proximity-gaps conjecture); the proven bounds are lower.
  The chosen parameters, and the proven bits they give, will be stated here.
- The Plonky3 CVE was a Fiat-Shamir binding flaw: two different statements could produce the
  same challenges. SHARD's statements must bind every public input, the circuit and the proof
  parameters into the transcript, and this is a named item for external review.

## Decision status

<span class="status-decided">Decided</span> A transparent, hash-based STARK with no elliptic-curve
wrap. **Stwo** is the proof system: on the benchmark it was about twice as fast at scale, produced
proofs about 2.7× smaller and verified faster than Plonky3, it is in production at large scale,
and its commitments use a standard hash (Blake2s).

<span class="status-decided">Decided</span> for the devnet: the spend circuit above, with
Poseidon2 as its in-circuit hash, pending external review. A transfer proves in about half a
second on a 2017 laptop.

<span class="status-decided">Decided</span> for the devnet: hide the witness inside the circuit
with random padding rows and a real-row selector, as above, rather than forking Stwo or moving to
another field.

<span class="status-open">Open</span> **External review of the hiding argument**; whether to
switch to a hiding mode inside Stwo if StarkWare ships one; FRI parameters that meet a stated
**proven** security target; who reviews the SHARD circuits, Poseidon2 and the Stwo prover code
SHARD depends on.

<span class="status-trigger">Would change if</span> review finds the padding argument does not hold
(Plonky3's hiding scheme on another field would then be the route), or the Stwo prover's own code
cannot be brought under an audit SHARD can rely on.
