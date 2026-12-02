use std::panic::{catch_unwind, AssertUnwindSafe};

use stwo::core::fields::m31::M31;

use crate::air::{OutputWitness, Public, SpendWitness};
use crate::hash::*;
use crate::poseidon2::m31;
use crate::proof::{prove, prove_unchecked, verify, Proof};

const SHRD: u64 = 1_000_000_000;

fn d(seed: u32) -> Digest {
    std::array::from_fn(|i| m31(seed.wrapping_mul(2654435761).wrapping_add(i as u32 * 40503)))
}

/// A sparse tree holding `leaves` at positions 0.., with paths computed the slow way.
struct Tree {
    levels: Vec<Vec<Digest>>,
}
impl Tree {
    fn new(leaves: &[Digest]) -> Tree {
        let zeros = empty_roots();
        let mut levels = vec![leaves.to_vec()];
        for l in 0..TREE_DEPTH {
            let below = &levels[l];
            let up = (0..below.len().div_ceil(2))
                .map(|i| {
                    let a = below[2 * i];
                    let b = below.get(2 * i + 1).copied().unwrap_or(zeros[l]);
                    node(&a, &b)
                })
                .collect();
            levels.push(up);
        }
        Tree { levels }
    }
    fn root(&self) -> Digest {
        self.levels[TREE_DEPTH][0]
    }
    fn path(&self, pos: u64) -> [Digest; TREE_DEPTH] {
        let zeros = empty_roots();
        std::array::from_fn(|l| {
            let i = ((pos >> l) ^ 1) as usize;
            self.levels[l].get(i).copied().unwrap_or(zeros[l])
        })
    }
}

struct Fixture {
    public: Public,
    spends: Vec<SpendWitness>,
    outputs: Vec<OutputWitness>,
}

/// Alice spends notes of 7 and 3 SHRD: 6 to Bob, 3.5 change, 0.5 fee.
fn transfer() -> Fixture {
    let nk = d(1);
    let alice = owner_tag(&nk);
    let bob = owner_tag(&d(2));
    let notes = [(7 * SHRD, d(10), d(11)), (3 * SHRD, d(12), d(13))];
    let mut leaves: Vec<Digest> = (0..5).map(|i| d(100 + i)).collect();
    let positions = [2u64, 4];
    for (k, (v, rho, r)) in notes.iter().enumerate() {
        leaves[positions[k] as usize] = note_commitment(*v, &alice, rho, r);
    }
    let tree = Tree::new(&leaves);
    let spends: Vec<SpendWitness> = notes
        .iter()
        .zip(positions)
        .map(|((v, rho, r), pos)| SpendWitness {
            nk,
            value: *v,
            rho: *rho,
            r: *r,
            position: pos,
            siblings: tree.path(pos),
        })
        .collect();
    let outputs = vec![
        OutputWitness { value: 6 * SHRD, owner: bob, rho: d(20), r: d(21) },
        OutputWitness { value: 3 * SHRD + SHRD / 2, owner: alice, rho: d(22), r: d(23) },
    ];
    let public = Public {
        anchor: tree.root(),
        nullifiers: spends
            .iter()
            .map(|s| nullifier(&s.nk, &note_commitment(s.value, &alice, &s.rho, &s.r), s.position))
            .collect(),
        commitments: outputs.iter().map(|o| note_commitment(o.value, &o.owner, &o.rho, &o.r)).collect(),
        claims: vec![],
        public_in: 0,
        public_out: SHRD / 2,
        binding: [7u8; 32],
    };
    Fixture { public, spends, outputs }
}

/// A cheating prover must get a proof out of Stwo and then have the verifier refuse it. A panic
/// does not count: it would hide whether the circuit itself catches the cheat.
fn rejected(p: &Public, f: impl FnOnce() -> Result<Proof, String>) -> bool {
    match catch_unwind(AssertUnwindSafe(f)) {
        Ok(Ok(proof)) => match verify(p, proof) {
            Err(e) => {
                println!("  verifier refused: {e}");
                true
            }
            Ok(()) => false,
        },
        Ok(Err(e)) => {
            println!("  prover refused: {e}");
            true
        }
        Err(_) => panic!("prover panicked instead of producing a proof"),
    }
}

#[test]
fn transfer_verifies() {
    let f = transfer();
    let proof = prove(&f.public, &f.spends, &f.outputs, &[]).unwrap();
    let json = serde_json::to_string(&proof).unwrap();
    println!("2-in 2-out proof: {} bytes estimated, {} bytes JSON", proof.size_estimate(), json.len());
    let back: Proof = serde_json::from_str(&json).unwrap();
    verify(&f.public, back).unwrap();
}

#[test]
fn deposit_verifies() {
    let o = OutputWitness { value: 10 * SHRD, owner: owner_tag(&d(3)), rho: d(30), r: d(31) };
    let p = Public {
        anchor: ZERO,
        nullifiers: vec![],
        commitments: vec![note_commitment(o.value, &o.owner, &o.rho, &o.r)],
        claims: vec![],
        public_in: 10 * SHRD,
        public_out: 0,
        binding: [1u8; 32],
    };
    verify(&p, prove(&p, &[], &[o], &[]).unwrap()).unwrap();
}

#[test]
fn withdrawal_without_outputs_verifies() {
    let f = transfer();
    let mut p = f.public.clone();
    p.commitments.clear();
    p.public_out = 10 * SHRD;
    verify(&p, prove(&p, &f.spends, &[], &[]).unwrap()).unwrap();
}

#[test]
fn changed_statement_is_rejected() {
    let f = transfer();
    let proof = prove(&f.public, &f.spends, &f.outputs, &[]).unwrap();
    let mut cases: Vec<(&str, Public)> = vec![];
    let mut p = f.public.clone();
    p.anchor[0] += M31::from_u32_unchecked(1);
    cases.push(("anchor", p));
    let mut p = f.public.clone();
    p.nullifiers[1][3] += M31::from_u32_unchecked(1);
    cases.push(("nullifier", p));
    let mut p = f.public.clone();
    p.commitments[0][7] += M31::from_u32_unchecked(1);
    cases.push(("commitment", p));
    let mut p = f.public.clone();
    p.public_out += 1;
    cases.push(("public_out", p));
    let mut p = f.public.clone();
    p.binding[31] ^= 1;
    cases.push(("binding", p));
    for (name, p) in cases {
        assert!(verify(&p, proof.clone()).is_err(), "changed {name} was accepted");
    }
}

#[test]
fn inflation_is_rejected() {
    // Bob's output is raised by 1 base unit and its commitment published to match.
    let f = transfer();
    let mut outputs = f.outputs.clone();
    outputs[0].value += 1;
    let mut p = f.public.clone();
    let o = &outputs[0];
    p.commitments[0] = note_commitment(o.value, &o.owner, &o.rho, &o.r);
    assert!(prove(&p, &f.spends, &outputs, &[]).is_err());
    assert!(rejected(&p, || prove_unchecked(&p, &f.spends, &outputs, &[])));
}

#[test]
fn spending_with_the_wrong_key_is_rejected() {
    // Mallory knows Alice's note opening and path, but not her nullifier key.
    let f = transfer();
    let mut spends = f.spends.clone();
    spends[0].nk = d(666);
    let mut p = f.public.clone();
    let cm = note_commitment(spends[0].value, &owner_tag(&spends[0].nk), &spends[0].rho, &spends[0].r);
    p.nullifiers[0] = nullifier(&spends[0].nk, &cm, spends[0].position);
    assert!(rejected(&p, || prove_unchecked(&p, &spends, &f.outputs, &[])));
}

#[test]
fn wrong_position_is_rejected() {
    // Claiming another position changes the nullifier; the path no longer matches.
    let f = transfer();
    let mut spends = f.spends.clone();
    spends[1].position ^= 1 << 20;
    let mut p = f.public.clone();
    let s = &spends[1];
    let cm = note_commitment(s.value, &owner_tag(&s.nk), &s.rho, &s.r);
    p.nullifiers[1] = nullifier(&s.nk, &cm, s.position);
    assert!(rejected(&p, || prove_unchecked(&p, &spends, &f.outputs, &[])));
}

/// Claim a 10 SHRD cache paying out 10.5 SHRD into one new note, with 0.1 SHRD fee.
fn claim_fixture() -> (Public, Digest, OutputWitness) {
    let ck = d(40);
    let o = OutputWitness { value: 10 * SHRD + SHRD / 2 - SHRD / 10, owner: owner_tag(&d(41)), rho: d(42), r: d(43) };
    let p = Public {
        anchor: ZERO,
        nullifiers: vec![],
        commitments: vec![note_commitment(o.value, &o.owner, &o.rho, &o.r)],
        claims: vec![cache_tag(&ck)],
        public_in: 10 * SHRD + SHRD / 2,
        public_out: SHRD / 10,
        binding: [9u8; 32],
    };
    (p, ck, o)
}

#[test]
fn cache_claim_verifies() {
    let (p, ck, o) = claim_fixture();
    verify(&p, prove(&p, &[], &[o], &[ck]).unwrap()).unwrap();
}

#[test]
fn claiming_with_the_wrong_cache_key_is_rejected() {
    let (p, _, o) = claim_fixture();
    assert!(prove(&p, &[], &[o.clone()], &[d(666)]).is_err());
    assert!(rejected(&p, || prove_unchecked(&p, &[], &[o], &[d(666)])));
}

#[test]
fn a_claim_proof_cannot_be_moved_to_another_cache() {
    let (p, ck, o) = claim_fixture();
    let proof = prove(&p, &[], &[o], &[ck]).unwrap();
    let mut other = p.clone();
    other.claims[0] = cache_tag(&d(77));
    assert!(verify(&other, proof).is_err());
}

#[test]
fn every_proof_is_freshly_randomized() {
    // Same transaction, same witness: the random padding must make the trace commitments differ,
    // and both proofs must still verify.
    let f = transfer();
    let a = prove(&f.public, &f.spends, &f.outputs, &[]).unwrap();
    let b = prove(&f.public, &f.spends, &f.outputs, &[]).unwrap();
    assert_ne!(a.commitments[1], b.commitments[1]);
    assert_eq!(a.commitments[0], b.commitments[0], "preprocessed columns depend only on the statement");
    verify(&f.public, a).unwrap();
    verify(&f.public, b).unwrap();
}

#[test]
fn padding_leaves_a_real_row_margin_above_what_a_proof_reveals() {
    use crate::air::{log_rows, real_rows, MIN_PAD_ROWS};
    use crate::proof::config;
    let revealed = 4 * config().fri_config.n_queries + 2 + 1;
    assert!(MIN_PAD_ROWS > revealed, "{MIN_PAD_ROWS} padding rows for {revealed} revealed evaluations");
    for (i, o, c) in [(0, 1, 0), (2, 2, 0), (4, 4, 4)] {
        assert!((1usize << log_rows(i, o, c)) - real_rows(i, o, c) >= MIN_PAD_ROWS);
    }
}
