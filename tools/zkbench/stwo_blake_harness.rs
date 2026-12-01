// SHARD benchmark harness (added locally for docs/zk-layer.md; not part of upstream Stwo).
#[cfg(test)]
mod shard_bench {
    use std::time::Instant;

    use stwo::core::fri::FriConfig;
    use stwo::core::pcs::PcsConfig;
    use stwo::core::vcs_lifted::blake2_merkle::Blake2sMerkleChannel;

    use crate::blake::air::{prove_blake, verify_blake};
    use crate::blake::N_ROUNDS;

    #[test]
    #[ignore]
    fn shard_bench_blake() {
        // ~100 bits conjectured: 10 bits of grinding + log_blowup 1 x 90 queries.
        let config = PcsConfig { pow_bits: 10, fri_config: FriConfig::new(0, 1, 90, 1), lifting_log_size: None };
        assert_eq!(config.security_bits(), 100);
        for log_n in [12u32, 14, 16] {
            let t = Instant::now();
            let proof = prove_blake::<Blake2sMerkleChannel>(log_n, config);
            let prove = t.elapsed();
            let size = proof.stark_proof.size_estimate();
            let t = Instant::now();
            verify_blake::<Blake2sMerkleChannel>(proof).unwrap();
            let verify = t.elapsed();
            let n = 1u64 << log_n;
            println!(
                "STWO blake2s log_n={log_n} instances={n} rounds={} prove_ms={} verify_ms={} proof_bytes={size} rounds_per_s={:.0}",
                n * N_ROUNDS as u64, prove.as_millis(), verify.as_millis(),
                (n * N_ROUNDS as u64) as f64 / prove.as_secs_f64()
            );
        }
    }
}
