# shard-spend

The private-transfer spend circuit: one Stwo proof per transaction, with Poseidon2 hashes over
Mersenne-31. Design, measurements and limits: `docs/zk-layer.md`.

**Hiding not yet reviewed.** Stwo 2.3.0 has no hiding mode, so the circuit hides its witness with
random padding rows. Proofs are sound; treat them as not private until the hiding argument is
externally reviewed. Devnet only.

```sh
cargo test --release                              # circuit tests, Poseidon2 vector check
cargo build --release                             # target/release/shard-spend
./target/release/shard-spend bench 5              # proving times on this machine
./target/release/shard-spend vectors              # hash vectors (node/blackfrost/testdata/spend_vectors.json)
```

`shard-spend prove` and `shard-spend verify` read JSON on stdin; the Go node (`node/blackfrost/proof.go`)
calls them. The toolchain is pinned in `rust-toolchain.toml`.
