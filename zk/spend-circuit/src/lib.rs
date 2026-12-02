//! SHARD private-transfer spend circuit.
//!
//! One proof covers a whole transaction: every spent note exists under a public tree root and
//! belongs to the prover, each nullifier is computed correctly, every new note commitment is
//! well formed, and value in equals value out. See `air.rs` for the layout and `hash.rs` for the
//! hash definitions the node software must match.
//!
//! **Hiding is a candidate, not yet reviewed.** Stwo 2.3.0 has no hiding mode, so the circuit
//! hides its witness with random padding rows (see `air.rs`). The proofs are sound (they cannot
//! be forged); do not rely on them for privacy until the hiding argument has been externally
//! reviewed. See docs/zk-layer.md.

pub mod air;
mod constants;
pub mod hash;
pub mod poseidon2;
pub mod proof;

#[cfg(test)]
mod tests;
