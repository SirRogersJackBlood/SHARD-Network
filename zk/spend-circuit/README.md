# shard-spend

The private-transfer spend circuit: one Stwo proof per transaction, with Poseidon2 hashes over
Mersenne-31. Design, measurements and limits: `docs/zk-layer.md`.

**Not zero-knowledge yet.** Stwo 2.3.0 has no hiding mode, so proofs are sound but leak partial
information about the notes they spend. Devnet only.

```sh
cargo test --release                              # circuit tests, Poseidon2 vector check
cargo build --release                             # target/release/shard-spend
./target/release/shard-spend bench 5              # proving times on this machine
./target/release/shard-spend vectors              # hash vectors (node/blackfrost/testdata/spend_vectors.json)
```

`shard-spend prove` and `shard-spend verify` read JSON on stdin; the Go node (`node/blackfrost/proof.go`)
calls them. The toolchain is pinned in `rust-toolchain.toml`.
