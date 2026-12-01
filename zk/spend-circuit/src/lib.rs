//! SHARD private-transfer spend circuit.
//!
//! One proof covers a whole transaction: every spent note exists under a public tree root and
//! belongs to the prover, each nullifier is computed correctly, every new note commitment is
//! well formed, and value in equals value out. See `air.rs` for the layout and `hash.rs` for the
//! hash definitions the node software must match.
//!
//! **Not zero-knowledge yet.** Stwo 2.3.0 has no hiding mode: a proof opens trace values at the
//! queried points, which leaks partial information about the witness. These proofs are sound
//! (they cannot be forged) but must not be relied on for privacy until a hiding commitment
//! scheme is in place. See docs/zk-layer.md.

pub mod air;
mod constants;
pub mod hash;
pub mod poseidon2;
pub mod proof;

#[cfg(test)]
mod tests;
