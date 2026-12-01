//! `shard-spend`: prove and verify private-transfer spends.
//!
//! ```text
//! shard-spend prove    < ProveRequest JSON   > {"proof": ...}
//! shard-spend verify   < VerifyRequest JSON  (exit 0 = valid, 1 = invalid, reason on stderr)
//! shard-spend vectors  > hash test vectors for other implementations
//! shard-spend bench    [runs]  proving and verifying times for common shapes
//! ```

use std::io::Read;
use std::process::ExitCode;
use std::time::Instant;

use shard_spend::air::{OutputWitness, Public, SpendWitness};
use shard_spend::hash::*;
use shard_spend::poseidon2::{m31, permute};
use shard_spend::proof::{parse_statement, parse_witness, prove, verify, Proof, ProveRequest, VerifyRequest};

fn stdin_json<T: serde::de::DeserializeOwned>() -> Result<T, String> {
    let mut s = String::new();
    std::io::stdin().read_to_string(&mut s).map_err(|e| e.to_string())?;
    serde_json::from_str(&s).map_err(|e| format!("bad request: {e}"))
}

fn cmd_prove() -> Result<(), String> {
    let req: ProveRequest = stdin_json()?;
    let (p, spends, outputs, claims) = parse_witness(&req)?;
    let proof = prove(&p, &spends, &outputs, &claims)?;
    println!("{}", serde_json::json!({ "proof": proof }));
    Ok(())
}

fn cmd_verify() -> Result<(), String> {
    let req: VerifyRequest = stdin_json()?;
    let p = parse_statement(&req.statement)?;
    let proof: Proof = serde_json::from_value(req.proof).map_err(|e| format!("bad proof: {e}"))?;
    verify(&p, proof)
}

fn seq(seed: u32) -> Digest {
    std::array::from_fn(|i| m31(seed * 16 + i as u32))
}

fn cmd_vectors() {
    let input: [_; 16] = std::array::from_fn(|i| m31(i as u32));
    let nk = seq(1);
    let owner = owner_tag(&nk);
    let (rho, r) = (seq(2), seq(3));
    let value = 123_456_789_012_345u64;
    let cm = note_commitment(value, &owner, &rho, &r);
    let siblings: [Digest; TREE_DEPTH] = std::array::from_fn(|l| seq(10 + l as u32));
    let position = 0xdead_beef_u64;
    let v = serde_json::json!({
        "permutation": { "input": input.map(|x| x.0), "output": permute(input).map(|x| x.0) },
        "nk": to_hex(&nk), "rho": to_hex(&rho), "r": to_hex(&r), "value": value,
        "owner_tag": to_hex(&owner),
        "note_commitment": to_hex(&cm),
        "position": position,
        "nullifier": to_hex(&nullifier(&nk, &cm, position)),
        "node": to_hex(&node(&rho, &r)),
        "siblings": siblings.iter().map(to_hex).collect::<Vec<_>>(),
        "merkle_root": to_hex(&merkle_root(&cm, position, &siblings)),
        "empty_root": to_hex(&empty_roots()[TREE_DEPTH]),
        "cache_tag": to_hex(&cache_tag(&nk)),
    });
    println!("{}", serde_json::to_string_pretty(&v).unwrap());
}

/// A transaction of the given shape over a tree of `n_in` notes, balanced with the fee.
fn sample(n_in: usize, n_out: usize) -> (Public, Vec<SpendWitness>, Vec<OutputWitness>) {
    let nk = seq(1);
    let owner = owner_tag(&nk);
    let zeros = empty_roots();
    let values: Vec<u64> = (0..n_in).map(|i| (i as u64 + 1) * 1_000_000_000).collect();
    let leaves: Vec<Digest> =
        (0..n_in).map(|i| note_commitment(values[i], &owner, &seq(100 + i as u32), &seq(200 + i as u32))).collect();
    // Build the levels of a small tree; every other node is an empty subtree.
    let mut levels = vec![leaves.clone()];
    for l in 0..TREE_DEPTH {
        let below = &levels[l];
        let up: Vec<Digest> = (0..below.len().div_ceil(2))
            .map(|i| node(&below[2 * i], below.get(2 * i + 1).unwrap_or(&zeros[l])))
            .collect();
        levels.push(up);
    }
    let spends: Vec<SpendWitness> = (0..n_in)
        .map(|i| SpendWitness {
            nk,
            value: values[i],
            rho: seq(100 + i as u32),
            r: seq(200 + i as u32),
            position: i as u64,
            siblings: std::array::from_fn(|l| {
                *levels[l].get((i >> l) ^ 1).unwrap_or(&zeros[l])
            }),
        })
        .collect();
    let total: u64 = values.iter().sum::<u64>() + if n_in == 0 { 10_000_000_000 } else { 0 };
    let fee = if n_in == 0 { 0 } else { 1_000_000 };
    let each = (total - fee) / n_out.max(1) as u64;
    let outputs: Vec<OutputWitness> = (0..n_out)
        .map(|k| OutputWitness { value: each, owner, rho: seq(300 + k as u32), r: seq(400 + k as u32) })
        .collect();
    let public_out = total - each * n_out as u64;
    let p = Public {
        anchor: levels[TREE_DEPTH].first().copied().unwrap_or(zeros[TREE_DEPTH]),
        nullifiers: spends
            .iter()
            .map(|s| nullifier(&nk, &note_commitment(s.value, &owner, &s.rho, &s.r), s.position))
            .collect(),
        commitments: outputs.iter().map(|o| note_commitment(o.value, &o.owner, &o.rho, &o.r)).collect(),
        claims: vec![],
        public_in: if n_in == 0 { total } else { 0 },
        public_out,
        binding: [0u8; 32],
    };
    (p, spends, outputs)
}

fn cmd_bench(runs: usize) {
    println!("shape        rows  prove_ms  verify_ms  proof_bytes  json_bytes");
    for (n_in, n_out) in [(0, 1), (1, 1), (1, 2), (2, 2), (4, 4)] {
        let (p, s, o) = sample(n_in, n_out);
        let mut prove_ms = vec![];
        let mut verify_ms = vec![];
        let mut sizes = (0, 0);
        for _ in 0..runs {
            let t = Instant::now();
            let proof = prove(&p, &s, &o, &[]).expect("prove");
            prove_ms.push(t.elapsed().as_secs_f64() * 1e3);
            sizes = (proof.size_estimate(), serde_json::to_string(&proof).unwrap().len());
            let t = Instant::now();
            verify(&p, proof).expect("verify");
            verify_ms.push(t.elapsed().as_secs_f64() * 1e3);
        }
        let med = |v: &mut Vec<f64>| {
            v.sort_by(|a, b| a.partial_cmp(b).unwrap());
            v[v.len() / 2]
        };
        let rows = 1usize << shard_spend::air::log_rows(n_in, n_out, 0);
        println!(
            "{n_in}-in {n_out}-out  {rows:>5}  {:>8.0}  {:>9.0}  {:>11}  {:>10}",
            med(&mut prove_ms),
            med(&mut verify_ms),
            sizes.0,
            sizes.1
        );
    }
}

fn main() -> ExitCode {
    let args: Vec<String> = std::env::args().collect();
    let result = match args.get(1).map(String::as_str) {
        Some("prove") => cmd_prove(),
        Some("verify") => cmd_verify(),
        Some("vectors") => {
            cmd_vectors();
            Ok(())
        }
        Some("bench") => {
            cmd_bench(args.get(2).and_then(|x| x.parse().ok()).unwrap_or(5));
            Ok(())
        }
        _ => Err("usage: shard-spend prove|verify|vectors|bench [runs]".into()),
    };
    match result {
        Ok(()) => ExitCode::SUCCESS,
        Err(e) => {
            eprintln!("shard-spend: {e}");
            ExitCode::FAILURE
        }
    }
}
