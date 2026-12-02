//! Proving and verifying a spend, and the JSON the node software exchanges with this crate.

use serde::{Deserialize, Serialize};
use stwo::core::air::Component;
use stwo::core::channel::{Blake2sChannel, Channel};
use stwo::core::fields::qm31::SecureField;
use stwo::core::fri::FriConfig;
use stwo::core::pcs::{CommitmentSchemeVerifier, PcsConfig};
use stwo::core::poly::circle::CanonicCoset;
use stwo::core::proof::StarkProof;
use stwo::core::vcs_lifted::blake2_merkle::{Blake2sMerkleChannel, Blake2sMerkleHasher};
use stwo::core::verifier::verify as stwo_verify;
use stwo::prover::backend::simd::SimdBackend;
use stwo::prover::poly::circle::PolyOps;
use stwo::prover::{prove as stwo_prove, CommitmentSchemeProver};
use stwo_constraint_framework::TraceLocationAllocator;
use num_traits::Zero;

use crate::air::{
    log_rows, main_columns, preprocessed_columns, public_delta, to_evaluations, OutputWitness,
    Public, SpendComponent, SpendEval, SpendWitness,
};
use crate::hash::{
    cache_tag, from_hex, merkle_root, note_commitment, nullifier, owner_tag, Digest, TREE_DEPTH,
    VALUE_BOUND,
};

pub type Proof = StarkProof<Blake2sMerkleHasher>;

/// Most notes a transaction may spend or create (the pool's policy, not a circuit limit).
pub const MAX_NOTES: usize = 4;

/// Blowup 4 with 40 queries gives 80 bits, plus 20 bits of proof of work: 100 bits of conjectured security, the target used in the
/// proof-system benchmark (docs/zk-layer.md).
pub const LOG_BLOWUP: u32 = 2;
pub fn config() -> PcsConfig {
    PcsConfig {
        pow_bits: 20,
        fri_config: FriConfig::new(0, LOG_BLOWUP, 40, 1),
        lifting_log_size: None,
    }
}

// ---------- JSON ----------

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct StatementJson {
    /// Tree root the spent notes' paths lead to (ignored when nothing is spent).
    pub anchor: String,
    pub nullifiers: Vec<String>,
    /// Commitments of the new notes.
    pub commitments: Vec<String>,
    /// Tags of Blackfrost caches claimed (their payout arrives as `public_in`).
    #[serde(default)]
    pub claims: Vec<String>,
    pub public_in: u64,
    /// Withdrawal plus fee.
    pub public_out: u64,
    /// Digest of everything else in the transaction (recipient, ciphertexts...). It is mixed
    /// into the proof transcript, so the proof cannot be moved onto a changed transaction.
    pub binding: String,
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct SpendJson {
    pub nk: String,
    pub value: u64,
    pub rho: String,
    pub r: String,
    pub position: u64,
    pub siblings: Vec<String>,
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct OutputJson {
    pub value: u64,
    pub owner: String,
    pub rho: String,
    pub r: String,
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct ProveRequest {
    pub statement: StatementJson,
    pub spends: Vec<SpendJson>,
    pub outputs: Vec<OutputJson>,
    /// Secret cache keys, one per claimed cache tag.
    #[serde(default)]
    pub claims: Vec<ClaimJson>,
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct ClaimJson {
    pub ck: String,
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct VerifyRequest {
    pub statement: StatementJson,
    pub proof: serde_json::Value,
}

fn hex32(s: &str) -> Result<[u8; 32], String> {
    if s.len() != 64 {
        return Err("binding must be 64 hex characters".into());
    }
    let mut b = [0u8; 32];
    for i in 0..32 {
        b[i] = u8::from_str_radix(&s[2 * i..2 * i + 2], 16).map_err(|e| e.to_string())?;
    }
    Ok(b)
}

pub fn parse_statement(s: &StatementJson) -> Result<Public, String> {
    let p = Public {
        anchor: from_hex(&s.anchor)?,
        nullifiers: s.nullifiers.iter().map(|x| from_hex(x)).collect::<Result<_, _>>()?,
        commitments: s.commitments.iter().map(|x| from_hex(x)).collect::<Result<_, _>>()?,
        claims: s.claims.iter().map(|x| from_hex(x)).collect::<Result<_, _>>()?,
        public_in: s.public_in,
        public_out: s.public_out,
        binding: hex32(&s.binding)?,
    };
    check_shape(&p)?;
    Ok(p)
}

fn check_shape(p: &Public) -> Result<(), String> {
    let (n_in, n_out, n_claims) = (p.nullifiers.len(), p.commitments.len(), p.claims.len());
    if n_in + n_out + n_claims == 0 || n_in > MAX_NOTES || n_out > MAX_NOTES || n_claims > MAX_NOTES {
        return Err(format!("up to {MAX_NOTES} each of spends, outputs and claims, and not all empty"));
    }
    if p.public_in >= VALUE_BOUND || p.public_out >= VALUE_BOUND {
        return Err("public amount out of range".into());
    }
    Ok(())
}

pub type Witness = (Public, Vec<SpendWitness>, Vec<OutputWitness>, Vec<Digest>);

pub fn parse_witness(req: &ProveRequest) -> Result<Witness, String> {
    let p = parse_statement(&req.statement)?;
    let spends = req
        .spends
        .iter()
        .map(|s| {
            if s.siblings.len() != TREE_DEPTH {
                return Err(format!("a path needs {TREE_DEPTH} siblings"));
            }
            let sib: Vec<Digest> = s.siblings.iter().map(|x| from_hex(x)).collect::<Result<_, _>>()?;
            Ok(SpendWitness {
                nk: from_hex(&s.nk)?,
                value: s.value,
                rho: from_hex(&s.rho)?,
                r: from_hex(&s.r)?,
                position: s.position,
                siblings: sib.try_into().unwrap(),
            })
        })
        .collect::<Result<Vec<_>, String>>()?;
    let outputs = req
        .outputs
        .iter()
        .map(|o| {
            Ok(OutputWitness {
                value: o.value,
                owner: from_hex(&o.owner)?,
                rho: from_hex(&o.rho)?,
                r: from_hex(&o.r)?,
            })
        })
        .collect::<Result<Vec<_>, String>>()?;
    let claims = req.claims.iter().map(|c| from_hex(&c.ck)).collect::<Result<Vec<_>, _>>()?;
    Ok((p, spends, outputs, claims))
}

// ---------- Proving ----------

/// Check the witness against the statement natively, so a bad request gets a clear error
/// instead of a proof that will not verify.
pub fn check_witness(
    p: &Public,
    spends: &[SpendWitness],
    outputs: &[OutputWitness],
    claims: &[Digest],
) -> Result<(), String> {
    check_shape(p)?;
    if spends.len() != p.nullifiers.len() || outputs.len() != p.commitments.len() || claims.len() != p.claims.len() {
        return Err("witness does not match the statement's shape".into());
    }
    for (j, ck) in claims.iter().enumerate() {
        if cache_tag(ck) != p.claims[j] {
            return Err(format!("claim {j}: key does not match the cache tag"));
        }
    }
    let mut total_in = p.public_in as u128;
    let mut total_out = p.public_out as u128;
    for (i, s) in spends.iter().enumerate() {
        if s.value >= VALUE_BOUND || s.position >= 1 << TREE_DEPTH {
            return Err(format!("spend {i}: value or position out of range"));
        }
        let cm = note_commitment(s.value, &owner_tag(&s.nk), &s.rho, &s.r);
        if merkle_root(&cm, s.position, &s.siblings) != p.anchor {
            return Err(format!("spend {i}: path does not lead to the anchor"));
        }
        if nullifier(&s.nk, &cm, s.position) != p.nullifiers[i] {
            return Err(format!("spend {i}: nullifier does not match"));
        }
        total_in += s.value as u128;
    }
    for (k, o) in outputs.iter().enumerate() {
        if o.value >= VALUE_BOUND {
            return Err(format!("output {k}: value out of range"));
        }
        if note_commitment(o.value, &o.owner, &o.rho, &o.r) != p.commitments[k] {
            return Err(format!("output {k}: commitment does not match"));
        }
        total_out += o.value as u128;
    }
    if total_in != total_out {
        return Err(format!("value does not balance: in {total_in}, out {total_out}"));
    }
    Ok(())
}

/// Bind the whole statement into the transcript before anything is committed.
fn mix_statement(channel: &mut Blake2sChannel, p: &Public) {
    let mut words: Vec<u32> = b"SHRD-spend v1\0\0\0"
        .chunks(4)
        .map(|c| u32::from_le_bytes(c.try_into().unwrap()))
        .collect();
    words.push(p.nullifiers.len() as u32);
    words.push(p.commitments.len() as u32);
    words.push(p.claims.len() as u32);
    for d in std::iter::once(&p.anchor).chain(&p.nullifiers).chain(&p.commitments).chain(&p.claims) {
        words.extend(d.iter().map(|x| x.0));
    }
    for v in [p.public_in, p.public_out] {
        words.push(v as u32);
        words.push((v >> 32) as u32);
    }
    words.extend(p.binding.chunks(4).map(|c| u32::from_le_bytes(c.try_into().unwrap())));
    channel.mix_u32s(&words);
}

fn component(p: &Public) -> SpendComponent {
    let log_n = log_rows(p.nullifiers.len(), p.commitments.len(), p.claims.len());
    SpendComponent::new(
        &mut TraceLocationAllocator::default(),
        SpendEval { log_n_rows: log_n, delta: public_delta(p) },
        SecureField::zero(),
    )
}

fn twiddles(log_n: u32) -> stwo::prover::poly::twiddles::TwiddleTree<SimdBackend> {
    SimdBackend::precompute_twiddles(
        CanonicCoset::new(log_n + 1 + LOG_BLOWUP).circle_domain().half_coset,
    )
}

/// Prove without checking the witness first. Only tests should call this directly.
pub fn prove_unchecked(
    p: &Public,
    spends: &[SpendWitness],
    outputs: &[OutputWitness],
    claims: &[Digest],
) -> Result<Proof, String> {
    let log_n = log_rows(spends.len(), outputs.len(), claims.len());
    let tw = twiddles(log_n);
    let channel = &mut Blake2sChannel::default();
    mix_statement(channel, p);
    let mut cs = CommitmentSchemeProver::<SimdBackend, Blake2sMerkleChannel>::new(config(), &tw);

    let mut tb = cs.tree_builder();
    tb.extend_evals(to_evaluations(preprocessed_columns(p), log_n));
    tb.commit(channel);

    let mut tb = cs.tree_builder();
    tb.extend_evals(to_evaluations(main_columns(p, spends, outputs, claims, &mut rand::rngs::OsRng), log_n));
    tb.commit(channel);

    let c = component(p);
    stwo_prove::<SimdBackend, Blake2sMerkleChannel>(&[&c], channel, cs).map_err(|e| format!("{e:?}"))
}

pub fn prove(p: &Public, spends: &[SpendWitness], outputs: &[OutputWitness], claims: &[Digest]) -> Result<Proof, String> {
    check_witness(p, spends, outputs, claims)?;
    prove_unchecked(p, spends, outputs, claims)
}

// ---------- Verifying ----------

/// The root of the preprocessed columns, rebuilt from the statement alone.
fn expected_preprocessed_root(p: &Public) -> <Blake2sMerkleHasher as stwo::core::vcs_lifted::merkle_hasher::MerkleHasherLifted>::Hash {
    let log_n = log_rows(p.nullifiers.len(), p.commitments.len(), p.claims.len());
    let tw = twiddles(log_n);
    let mut cs = CommitmentSchemeProver::<SimdBackend, Blake2sMerkleChannel>::new(config(), &tw);
    let mut tb = cs.tree_builder();
    tb.extend_evals(to_evaluations(preprocessed_columns(p), log_n));
    tb.commit(&mut Blake2sChannel::default());
    cs.roots()[0]
}

pub fn verify(p: &Public, proof: Proof) -> Result<(), String> {
    check_shape(p)?;
    if proof.config != config() {
        return Err("proof uses different security parameters".into());
    }
    // Preprocessed columns, trace, composition polynomial.
    if proof.commitments.len() != 3 {
        return Err("proof must commit exactly three trees".into());
    }
    if proof.commitments[0] != expected_preprocessed_root(p) {
        return Err("proof was not made for this statement".into());
    }
    let channel = &mut Blake2sChannel::default();
    mix_statement(channel, p);
    let cs = &mut CommitmentSchemeVerifier::<Blake2sMerkleChannel>::new(config());
    let c = component(p);
    let sizes = c.trace_log_degree_bounds();
    cs.commit(proof.commitments[0], &sizes[0], channel);
    cs.commit(proof.commitments[1], &sizes[1], channel);
    stwo_verify(&[&c], channel, cs, proof).map_err(|e| format!("{e}"))
}
