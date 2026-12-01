# Data availability: RedTail-X

Laptops sleep and go offline. RedTail-X keeps SHARD's data recoverable anyway: every object is
split into **6 shards**, stored on different nodes, and **any 4 of the 6 rebuild it**.

:::{warning}
**RedTail-X provides availability, not secrecy.** Parity shards are linear combinations of the
data and reveal it. Anything private is encrypted (or held as threshold shares) *before* it is
encoded; see {doc}`privacy-layer`.
:::

## The code

| Property | Value |
|---|---|
| Layout | 4 data shards + 2 parity shards (systematic: data shards are the data itself) |
| Field | GF(2⁸), primitive polynomial x⁸ + x⁴ + x³ + x² + 1 (`0x11D`), generator 2 |
| Parity | Cauchy matrix: row *i*, column *j* is 1 / ((4 + *i*) ⊕ *j*) |
| Guarantee | Any 4 of the 6 shards rebuild the data: every 4×4 submatrix of the generator is invertible (checked exhaustively in the tests) |
| Overhead | 1.5× the original size |
| Padding | Data is zero-padded to a multiple of 4 bytes; the true length is in the manifest |

This is a fresh SHARD implementation (`node/redtailx`). It is **not** byte-compatible with
earlier RedTail-X code.

## Commitments and corrupt shards

An erasure code repairs *missing* shards, not *wrong* ones. So every shard is committed to, and
a shard that does not match its commitment is treated as missing.

- **Shard root.** Each shard is cut into 1 KiB chunks. Leaves are
  `SHAKE256("SHRD-rtx-leaf v1" ‖ u32 index ‖ chunk)`; inner nodes are
  `SHAKE256("SHRD-rtx-node v1" ‖ left ‖ right)`. An odd node at the end of a level moves up
  unchanged. An empty shard has the root `SHAKE256("SHRD-rtx-empty v1")`.
- **Manifest.** Version, layout (4+2), data length, shard size, chunk size and the 6 shard roots.
- **Manifest ID.** `SHAKE256("SHRD-rtx-manifest v1" ‖ fixed binary encoding)`, 32 bytes. This is
  what the chain records; anyone holding it can check any shard or chunk.

When decoding, shards that fail their root are rejected and reported. Up to two missing **or**
corrupt shards in total are survivable; with three, decoding refuses rather than returning wrong
data.

## Storage challenges

To check that a node still stores its shard ({doc}`node-incentives`), the network names a random
chunk. The node answers with the chunk and its Merkle path. The verifier checks the path against
the shard root in the manifest and also checks the chunk has the exact length its position
implies, so a short or padded answer fails.

```text
shard-rtx prove DIR -shard 2 -chunk 17 -out proof.json
shard-rtx verify DIR proof.json
```

## Verification

- **Independent reference.** A separate Python implementation (`node/redtailx/testdata/reference.py`)
  uses bit-by-bit field multiplication instead of log tables. It generates the test vectors, and
  the Go code must match them byte for byte: field inverses, the parity matrix, every shard,
  every root, every manifest ID and proof paths. These vectors caught a real initialisation-order
  bug during development.
- **Exhaustive tests.** All 22 patterns of up to two lost shards are rebuilt for several sizes,
  including 0, 1 and sizes that are not multiples of 4; corrupt shards are rejected; every chunk
  of every shard proves and verifies; tampered chunks, wrong indexes and wrong roots are refused.
- **Fuzzing.** Random data with random losses round-trips.

Measured on a 2017 laptop CPU (Intel i7-8550U): about 70 MB/s to encode and about 70 MB/s to
decode with two shards missing, including all hashing. Hashing dominates; the erasure arithmetic
alone runs at about 170 MB/s.

## Decision status

<span class="status-decided">Decided</span> A 4+2 systematic Cauchy Reed-Solomon code over
GF(2⁸) with polynomial `0x11D`; SHAKE256 chunk Merkle roots with the labels above; the manifest
and its ID; corrupt shards treated as missing; storage challenges by chunk and Merkle path.

<span class="status-open">Open</span> How shards are assigned to nodes and moved when nodes
leave; challenge frequency; whether larger objects use more shards (for example 8+4) for wider
spread; SIMD speed-ups.

<span class="status-trigger">Would change if</span> measured node churn makes losing more than
two of six holders in one repair period likely; the layout would then widen before launch.
