//! The spend AIR: one Poseidon2 permutation per row, with selector columns that wire the rows
//! of each note together.
//!
//! # Layout
//!
//! A transaction with `n_in` spent notes and `n_out` new notes uses `40 n_in + 4 n_out` rows,
//! padded to a power of two (at least 16):
//!
//! | Block | Rows | Permutation input |
//! |---|---|---|
//! | spend | `OWNER` | `[nk | 1, 0..]`; output must equal the `own` register |
//! | | `CM1..CM4` | note-commitment sponge over `own`, `rho`, `r`, value limbs; output must equal `cm` |
//! | | `M1..M32` | tree path: `[cur | sib]` or `[sib | cur]` by the position bit; `cur` is `cm`, then the previous row's output; the last output must equal the public anchor |
//! | | `NF1..NF3` | nullifier sponge over `nk`, `cm`, position; output must equal the public nullifier |
//! | new note | `CM1..CM4` | as above; output must equal the public commitment |
//! | cache claim | `CLAIM` | `[ck | 4, 0..]`; output must equal the public cache tag |
//!
//! Registers (`nk`, `own`, `rho`, `r`, value, `cm`) are columns held constant inside a block.
//! A running total adds each spent value and subtracts each new value at the block's first
//! row; on the last row it must balance the public amounts, limb by limb with small carries.
//!
//! Every selector and every public value is a preprocessed column that the verifier rebuilds
//! from the public statement, and the verifier checks the committed root of those columns.
//!
//! # Hiding (candidate zero-knowledge mode, pending external review)
//!
//! Stwo 2.3.0 has no hiding mode, so the circuit hides the witness itself. After the real rows
//! come at least `MIN_PAD_ROWS` rows of fresh uniform randomness in every main-trace column, and
//! every constraint is multiplied by the preprocessed `real` selector, so padding rows carry no
//! constraint at all. Each column is then a polynomial fixed by its real values *and* its random
//! values. A proof reveals, per column, its evaluations at the queried points of the evaluation
//! domain and their fold siblings, at the previous-row shift of each (through the composition
//! polynomial), at the two out-of-domain points, and one linear combination through FRI's last
//! layer: at most `4 × 40 + 2 + 1 = 163` linear functionals. With more independent uniform
//! padding values than that, those evaluations are uniformly distributed whatever the real rows
//! hold. This argument, and the hiding of unopened Merkle leaves (each leaf hashes hundreds of
//! such values), is what an external review must check.

use num_traits::{One, Zero};
use stwo::core::fields::m31::{BaseField, M31};
use stwo::core::poly::circle::CanonicCoset;
use stwo::core::utils::{bit_reverse_index, coset_index_to_circle_domain_index};
use stwo::prover::backend::simd::column::BaseColumn;
use stwo::prover::backend::simd::SimdBackend;
use stwo::prover::poly::circle::CircleEvaluation;
use stwo::prover::poly::BitReversedOrder;
use stwo_constraint_framework::preprocessed_columns::PreProcessedColumnId;
use stwo_constraint_framework::{EvalAtRow, FrameworkComponent, FrameworkEval, ORIGINAL_TRACE_IDX};

use crate::hash::{
    position_limbs, value_limbs, Digest, TAG_CACHE, TAG_NOTE, TAG_NULLIFIER, TAG_OWNER, TREE_DEPTH,
    VALUE_LIMBS, VALUE_LIMB_BITS,
};
use crate::poseidon2::{
    external_linear, internal_linear, m31, permute_with_columns, rc_final, rc_initial,
    rc_internal, HALF_FULL_ROUNDS, PARTIAL_ROUNDS, PERM_COLUMNS, WIDTH,
};

pub const SPEND_ROWS: usize = 5 + TREE_DEPTH + 3;
pub const OUTPUT_ROWS: usize = 4;
const MIN_LOG_ROWS: u32 = 4;
/// Random padding rows (see "Hiding" above): more than the 163 evaluations a proof can reveal.
pub const MIN_PAD_ROWS: usize = 192;
const VALUE_BITS: usize = VALUE_LIMBS * VALUE_LIMB_BITS as usize;
const CARRY_BITS: usize = 8;

/// Main-trace column count: permutation, then sib, bit, registers, running sums, bits.
pub const N_COLUMNS: usize = PERM_COLUMNS + 8 + 1 + 8 * 4 + VALUE_LIMBS + 8 + 2 + 3 + VALUE_BITS + CARRY_BITS;

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
enum Kind {
    Owner,
    Cm1,
    Cm2,
    Cm3,
    Cm4,
    M1,
    MRest,
    Nf1,
    Nf2,
    Nf3,
    Claim,
    Pad,
}
const KINDS: [Kind; 10] = [
    Kind::Owner,
    Kind::Cm1,
    Kind::Cm2,
    Kind::Cm3,
    Kind::Cm4,
    Kind::M1,
    Kind::MRest,
    Kind::Nf1,
    Kind::Nf2,
    Kind::Nf3,
];

/// Preprocessed columns, in the order the AIR first reads them.
const PP_NAMES: [&str; 27] = [
    "k_owner", "k_cm1", "k_cm2", "k_cm3", "k_cm4", "k_m1", "k_mrest", "k_nf1", "k_nf2", "k_nf3",
    "pub_sel", "pub0", "pub1", "pub2", "pub3", "pub4", "pub5", "pub6", "pub7", "same_prev",
    "pow_lo", "pow_hi", "vsign", "first", "last", "k_claim", "real",
];

fn pp_id(name: &str) -> PreProcessedColumnId {
    PreProcessedColumnId { id: format!("shard_spend_{name}") }
}

/// What the verifier knows.
#[derive(Clone, Debug)]
pub struct Public {
    pub anchor: Digest,
    pub nullifiers: Vec<Digest>,
    pub commitments: Vec<Digest>,
    /// Tags of the Blackfrost caches this transaction claims.
    pub claims: Vec<Digest>,
    pub public_in: u64,
    /// Value leaving the pool: withdrawal plus fee.
    pub public_out: u64,
    pub binding: [u8; 32],
}

/// A note being spent, with everything needed to prove it.
#[derive(Clone, Debug)]
pub struct SpendWitness {
    pub nk: Digest,
    pub value: u64,
    pub rho: Digest,
    pub r: Digest,
    pub position: u64,
    pub siblings: [Digest; TREE_DEPTH],
}

/// A note being created.
#[derive(Clone, Debug)]
pub struct OutputWitness {
    pub value: u64,
    pub owner: Digest,
    pub rho: Digest,
    pub r: Digest,
}

/// Rows that carry the statement; everything after them is random padding.
pub fn real_rows(n_in: usize, n_out: usize, n_claims: usize) -> usize {
    SPEND_ROWS * n_in + OUTPUT_ROWS * n_out + n_claims
}

pub fn log_rows(n_in: usize, n_out: usize, n_claims: usize) -> u32 {
    let used = real_rows(n_in, n_out, n_claims) + MIN_PAD_ROWS;
    used.next_power_of_two().ilog2().max(MIN_LOG_ROWS)
}

fn neg(x: M31) -> M31 {
    M31::zero() - x
}

/// The signed public difference per limb: `public_in - public_out`.
pub fn public_delta(p: &Public) -> [M31; VALUE_LIMBS] {
    let a = value_limbs(p.public_in);
    let b = value_limbs(p.public_out);
    std::array::from_fn(|k| a[k] - b[k])
}

/// Row kinds for a shape.
fn kinds(n_in: usize, n_out: usize, n_claims: usize, n_rows: usize) -> Vec<Kind> {
    let mut k = Vec::with_capacity(n_rows);
    for _ in 0..n_in {
        k.extend([Kind::Owner, Kind::Cm1, Kind::Cm2, Kind::Cm3, Kind::Cm4, Kind::M1]);
        k.extend(std::iter::repeat(Kind::MRest).take(TREE_DEPTH - 1));
        k.extend([Kind::Nf1, Kind::Nf2, Kind::Nf3]);
    }
    for _ in 0..n_out {
        k.extend([Kind::Cm1, Kind::Cm2, Kind::Cm3, Kind::Cm4]);
    }
    k.extend(std::iter::repeat(Kind::Claim).take(n_claims));
    k.resize(n_rows, Kind::Pad);
    k
}

/// Preprocessed columns in logical row order.
pub fn preprocessed_columns(p: &Public) -> Vec<Vec<M31>> {
    let (n_in, n_out, n_claims) = (p.nullifiers.len(), p.commitments.len(), p.claims.len());
    let n = 1usize << log_rows(n_in, n_out, n_claims);
    let kinds = kinds(n_in, n_out, n_claims, n);
    let mut cols = vec![vec![M31::zero(); n]; PP_NAMES.len()];
    let one = M31::one();
    let out_start = SPEND_ROWS * n_in;
    for (row, kind) in kinds.iter().enumerate() {
        if let Some(i) = KINDS.iter().position(|k| k == kind) {
            cols[i][row] = one;
        }
        if *kind == Kind::Claim {
            cols[25][row] = one;
        }
        // Block structure.
        let (in_block, block_start) = if row < out_start {
            (true, row % SPEND_ROWS == 0)
        } else if row < out_start + OUTPUT_ROWS * n_out {
            (true, (row - out_start) % OUTPUT_ROWS == 0)
        } else {
            (false, false)
        };
        cols[19][row] = if in_block && !block_start { one } else { M31::zero() };
        if block_start {
            cols[22][row] = if row < out_start { one } else { neg(one) };
        }
        // Position weights on tree rows.
        if row < out_start {
            let off = row % SPEND_ROWS;
            if (5..5 + TREE_DEPTH).contains(&off) {
                let level = off - 5;
                if level < 16 {
                    cols[20][row] = m31(1 << level);
                } else {
                    cols[21][row] = m31(1 << (level - 16));
                }
            }
        }
    }
    // Public checks.
    let mut set_pub = |row: usize, d: &Digest| {
        cols[10][row] = one;
        for i in 0..8 {
            cols[11 + i][row] = d[i];
        }
    };
    for (j, nf) in p.nullifiers.iter().enumerate() {
        set_pub(SPEND_ROWS * j + 5 + TREE_DEPTH - 1, &p.anchor);
        set_pub(SPEND_ROWS * j + SPEND_ROWS - 1, nf);
    }
    for (k, cm) in p.commitments.iter().enumerate() {
        set_pub(out_start + OUTPUT_ROWS * k + 3, cm);
    }
    let claim_start = out_start + OUTPUT_ROWS * n_out;
    for (j, tag) in p.claims.iter().enumerate() {
        set_pub(claim_start + j, tag);
    }
    let real = real_rows(n_in, n_out, n_claims);
    for row in 0..real {
        cols[26][row] = one;
    }
    cols[23][0] = one;
    cols[24][real - 1] = one; // the balance check sits on the last real row
    cols
}

/// Main trace in logical row order. Does not check the witness; `prove` does that first.
pub fn main_columns<R: rand::RngCore>(
    p: &Public,
    spends: &[SpendWitness],
    outputs: &[OutputWitness],
    claims: &[Digest],
    rng: &mut R,
) -> Vec<Vec<M31>> {
    let n = 1usize << log_rows(spends.len(), outputs.len(), claims.len());
    let real = real_rows(spends.len(), outputs.len(), claims.len());
    let pp = preprocessed_columns(p);
    let mut rows: Vec<Vec<M31>> = Vec::with_capacity(n);
    let z8 = [M31::zero(); 8];

    struct Regs {
        nk: Digest,
        own: Digest,
        rho: Digest,
        r: Digest,
        value: u64,
        cm: Digest,
    }
    let push_block = |rows: &mut Vec<Vec<M31>>, regs: &Regs, perms: Vec<([M31; WIDTH], Digest, M31)>| {
        for (input, sib, bit) in perms {
            let (perm_cols, _) = permute_with_columns(input);
            let mut row = perm_cols;
            row.extend_from_slice(&sib);
            row.push(bit);
            for d in [&regs.nk, &regs.own, &regs.rho, &regs.r] {
                row.extend_from_slice(d);
            }
            row.extend_from_slice(&value_limbs(regs.value));
            row.extend_from_slice(&regs.cm);
            rows.push(row);
        }
    };
    let add8 = |s: &[M31; WIDTH], b: &[M31]| -> [M31; WIDTH] {
        let mut t = *s;
        for (i, x) in b.iter().enumerate() {
            t[i] += *x;
        }
        t
    };
    let tagged = |d: &Digest, tag: u32| -> [M31; WIDTH] {
        let mut s = [M31::zero(); WIDTH];
        s[..8].copy_from_slice(d);
        s[8] = m31(tag);
        s
    };
    let out = |s: [M31; WIDTH]| permute_with_columns(s).1;

    // Note-commitment sponge rows; returns their inputs and the commitment.
    let cm_rows = |own: &Digest, rho: &Digest, r: &Digest, value: u64| {
        let i1 = tagged(own, TAG_NOTE);
        let i2 = add8(&out(i1), rho);
        let i3 = add8(&out(i2), r);
        let i4 = add8(&out(i3), &value_limbs(value));
        let o4 = out(i4);
        let cm: Digest = std::array::from_fn(|i| o4[i]);
        (vec![i1, i2, i3, i4], cm)
    };

    for w in spends {
        let own: Digest = std::array::from_fn(|i| out(tagged(&w.nk, TAG_OWNER))[i]);
        let (cm_inputs, cm) = cm_rows(&own, &w.rho, &w.r, w.value);
        let mut perms = vec![(tagged(&w.nk, TAG_OWNER), z8, M31::zero())];
        perms.extend(cm_inputs.into_iter().map(|s| (s, z8, M31::zero())));
        let mut cur = cm;
        for (level, sib) in w.siblings.iter().enumerate() {
            let bit = (w.position >> level) & 1;
            let mut s = [M31::zero(); WIDTH];
            let (l, r) = if bit == 0 { (&cur, sib) } else { (sib, &cur) };
            s[..8].copy_from_slice(l);
            s[8..].copy_from_slice(r);
            perms.push((s, *sib, m31(bit as u32)));
            let o = out(s);
            cur = std::array::from_fn(|i| o[i]);
        }
        let n1 = tagged(&w.nk, TAG_NULLIFIER);
        let n2 = add8(&out(n1), &cm);
        let n3 = add8(&out(n2), &position_limbs(w.position));
        perms.extend([n1, n2, n3].map(|s| (s, z8, M31::zero())));
        let regs = Regs { nk: w.nk, own, rho: w.rho, r: w.r, value: w.value, cm };
        push_block(&mut rows, &regs, perms);
    }
    for o in outputs {
        let (cm_inputs, cm) = cm_rows(&o.owner, &o.rho, &o.r, o.value);
        let regs = Regs { nk: z8, own: o.owner, rho: o.rho, r: o.r, value: o.value, cm };
        push_block(&mut rows, &regs, cm_inputs.into_iter().map(|s| (s, z8, M31::zero())).collect());
    }
    for ck in claims {
        let regs = Regs { nk: *ck, own: z8, rho: z8, r: z8, value: 0, cm: z8 };
        push_block(&mut rows, &regs, vec![(tagged(ck, TAG_CACHE), z8, M31::zero())]);
    }

    // Running sums and bits.
    let mut acc = [M31::zero(); 2];
    let mut bal = [M31::zero(); VALUE_LIMBS];
    let mut bal_int = [0i64; VALUE_LIMBS];
    let base = PERM_COLUMNS + 9 + 32;
    for row in 0..real {
        let same_prev = pp[19][row];
        let bit = rows[row][PERM_COLUMNS + 8];
        for h in 0..2 {
            acc[h] = same_prev * acc[h] + bit * pp[20 + h][row];
        }
        let v: [M31; VALUE_LIMBS] = std::array::from_fn(|k| rows[row][base + k]);
        let sign = pp[22][row];
        let first = pp[23][row];
        for k in 0..VALUE_LIMBS {
            bal[k] = (M31::one() - first) * bal[k] + sign * v[k];
            if sign == M31::one() {
                bal_int[k] += v[k].0 as i64;
            } else if sign == neg(M31::one()) {
                bal_int[k] -= v[k].0 as i64;
            }
        }
        let r = &mut rows[row];
        r.extend_from_slice(&acc);
        r.extend_from_slice(&bal);
        // Value bits of this row's register value.
        for k in 0..VALUE_LIMBS {
            let limb = v[k].0;
            for i in 0..VALUE_LIMB_BITS {
                r.push(m31((limb >> i) & 1));
            }
        }
        r.extend(std::iter::repeat(M31::zero()).take(CARRY_BITS));
    }
    // Carries on the last row: (bal_k + d_k + c_{k-1}) = c_k * 2^20.
    let pin = value_limbs(p.public_in);
    let pout = value_limbs(p.public_out);
    let mut carry = 0i64;
    let mut carries = [0i64; 2];
    for k in 0..VALUE_LIMBS {
        let l = bal_int[k] + pin[k].0 as i64 - pout[k].0 as i64 + carry;
        carry = l >> VALUE_LIMB_BITS; // exact when the transaction balances
        if k < 2 {
            carries[k] = carry;
        }
    }
    let last = &mut rows[real - 1];
    let cb = N_COLUMNS - CARRY_BITS;
    for (k, c) in carries.iter().enumerate() {
        let biased = (c + 8).clamp(0, 15) as u32;
        for i in 0..4 {
            last[cb + 4 * k + i] = m31((biased >> i) & 1);
        }
    }
    // Padding: fresh uniform values in every column, constrained by nothing.
    while rows.len() < n {
        rows.push((0..N_COLUMNS).map(|_| random_m31(rng)).collect());
    }
    for r in &rows {
        assert_eq!(r.len(), N_COLUMNS);
    }
    (0..N_COLUMNS).map(|c| rows.iter().map(|r| r[c]).collect()).collect()
}

/// A uniform element of M31, by rejection.
fn random_m31<R: rand::RngCore>(rng: &mut R) -> M31 {
    loop {
        let x = rng.next_u32() & 0x7fff_ffff;
        if x != 0x7fff_ffff {
            return M31::from_u32_unchecked(x);
        }
    }
}

/// Put logical rows into the bit-reversed circle-domain order the prover expects.
pub fn to_evaluations(
    cols: Vec<Vec<M31>>,
    log_n: u32,
) -> Vec<CircleEvaluation<SimdBackend, BaseField, BitReversedOrder>> {
    let n = 1usize << log_n;
    let domain = CanonicCoset::new(log_n).circle_domain();
    cols.into_iter()
        .map(|col| {
            let mut placed = vec![M31::zero(); n];
            for (i, v) in col.into_iter().enumerate() {
                placed[bit_reverse_index(coset_index_to_circle_domain_index(i, log_n), log_n)] = v;
            }
            CircleEvaluation::new(domain, BaseColumn::from_iter(placed))
        })
        .collect()
}

pub type SpendComponent = FrameworkComponent<SpendEval>;

#[derive(Clone)]
pub struct SpendEval {
    pub log_n_rows: u32,
    /// `public_in - public_out`, per 20-bit limb.
    pub delta: [M31; VALUE_LIMBS],
}

/// One S-box: reads the committed `x^2`, `x^3` and `x^5` columns for input `x` and constrains
/// each as a product of two, on real rows only (degree 3 with the selector). Returns the output
/// column, and its previous-row value if `with_prev`.
fn sbox<E: EvalAtRow>(eval: &mut E, real: &E::F, x: E::F, with_prev: bool) -> (E::F, Option<E::F>) {
    let sq = eval.next_trace_mask();
    eval.add_constraint(real.clone() * (sq.clone() - x.clone() * x.clone()));
    let cube = eval.next_trace_mask();
    eval.add_constraint(real.clone() * (cube.clone() - sq.clone() * x));
    let (prev, y) = if with_prev {
        let [p, y] = eval.next_interaction_mask(ORIGINAL_TRACE_IDX, [-1, 0]);
        (Some(p), y)
    } else {
        (None, eval.next_trace_mask())
    };
    eval.add_constraint(real.clone() * (y.clone() - sq * cube));
    (y, prev)
}

impl FrameworkEval for SpendEval {
    fn log_size(&self) -> u32 {
        self.log_n_rows
    }

    /// Every constraint has degree at most 3, so the composition fits in twice the trace size.
    fn max_constraint_log_degree_bound(&self) -> u32 {
        self.log_n_rows + 1
    }

    fn evaluate<E: EvalAtRow>(&self, mut eval: E) -> E {
        let c = |x: M31| E::F::from(x);
        let one = || E::F::one();

        // Preprocessed columns.
        let pp: Vec<E::F> = PP_NAMES.iter().map(|n| eval.get_preprocessed_column(pp_id(n))).collect();
        let k = |kind: Kind| pp[KINDS.iter().position(|x| *x == kind).unwrap()].clone();
        let pub_sel = pp[10].clone();
        let pubv: [E::F; 8] = std::array::from_fn(|i| pp[11 + i].clone());
        let (same_prev, pow_lo, pow_hi) = (pp[19].clone(), pp[20].clone(), pp[21].clone());
        let (vsign, first, last) = (pp[22].clone(), pp[23].clone(), pp[24].clone());
        let k_claim = pp[25].clone();
        let real = pp[26].clone();

        // The permutation.
        let inp: [E::F; WIDTH] = std::array::from_fn(|_| eval.next_trace_mask());
        let mut s = inp.clone();
        external_linear(&mut s);
        for r in 0..HALF_FULL_ROUNDS {
            for i in 0..WIDTH {
                s[i] = sbox(&mut eval, &real, s[i].clone() + c(rc_initial(r, i)), false).0;
            }
            external_linear(&mut s);
        }
        for r in 0..PARTIAL_ROUNDS {
            s[0] = sbox(&mut eval, &real, s[0].clone() + c(rc_internal(r)), false).0;
            internal_linear(&mut s);
        }
        let mut prev_last: [E::F; WIDTH] = std::array::from_fn(|_| E::F::zero());
        for r in 0..HALF_FULL_ROUNDS {
            let last_round = r == HALF_FULL_ROUNDS - 1;
            for i in 0..WIDTH {
                let (y, p) = sbox(&mut eval, &real, s[i].clone() + c(rc_final(r, i)), last_round);
                if let Some(p) = p {
                    prev_last[i] = p;
                }
                s[i] = y;
            }
            external_linear(&mut s);
        }
        let out = s;
        let mut out_prev = prev_last;
        external_linear(&mut out_prev);

        // Witness columns.
        let sib: [E::F; 8] = std::array::from_fn(|_| eval.next_trace_mask());
        let bit = eval.next_trace_mask();
        let reg = |eval: &mut E, n: usize| -> Vec<(E::F, E::F)> {
            (0..n)
                .map(|_| {
                    let [p, cur] = eval.next_interaction_mask(ORIGINAL_TRACE_IDX, [-1, 0]);
                    (p, cur)
                })
                .collect()
        };
        let nk = reg(&mut eval, 8);
        let own = reg(&mut eval, 8);
        let rho = reg(&mut eval, 8);
        let rr = reg(&mut eval, 8);
        let val = reg(&mut eval, VALUE_LIMBS);
        let cm = reg(&mut eval, 8);
        let acc = reg(&mut eval, 2);
        let bal = reg(&mut eval, VALUE_LIMBS);
        let vbits: Vec<E::F> = (0..VALUE_BITS).map(|_| eval.next_trace_mask()).collect();
        let cbits: Vec<E::F> = (0..CARRY_BITS).map(|_| eval.next_trace_mask()).collect();
        let cur = |v: &Vec<(E::F, E::F)>| -> Vec<E::F> { v.iter().map(|x| x.1.clone()).collect() };

        // Bits are bits.
        for b in std::iter::once(&bit).chain(&vbits).chain(&cbits) {
            eval.add_constraint(real.clone() * b.clone() * (b.clone() - one()));
        }
        // Value limbs are made of their 20 bits, so each limb is below 2^20.
        for kk in 0..VALUE_LIMBS {
            let mut sum = E::F::zero();
            for i in 0..VALUE_LIMB_BITS as usize {
                sum += vbits[kk * VALUE_LIMB_BITS as usize + i].clone() * m31(1 << i);
            }
            eval.add_constraint(real.clone() * (val[kk].1.clone() - sum));
        }
        // Registers are constant inside a block.
        for regs in [&nk, &own, &rho, &rr, &val, &cm] {
            for (p, cur) in regs.iter() {
                eval.add_constraint(same_prev.clone() * (cur.clone() - p.clone()));
            }
        }
        // Position accumulators.
        for (h, pow) in [pow_lo, pow_hi].into_iter().enumerate() {
            eval.add_constraint(
                real.clone()
                    * (acc[h].1.clone() - same_prev.clone() * acc[h].0.clone() - bit.clone() * pow),
            );
        }
        // Running balance.
        for kk in 0..VALUE_LIMBS {
            eval.add_constraint(
                real.clone()
                    * (bal[kk].1.clone()
                        - (one() - first.clone()) * bal[kk].0.clone()
                        - vsign.clone() * val[kk].1.clone()),
            );
        }
        // Final balance with carries c_k = (4 bits) - 8.
        let carry = |j: usize| -> E::F {
            let mut x = c(neg(m31(8)));
            for i in 0..4 {
                x += cbits[4 * j + i].clone() * m31(1 << i);
            }
            x
        };
        let two20 = m31(1 << VALUE_LIMB_BITS);
        let d = self.delta;
        eval.add_constraint(last.clone() * (bal[0].1.clone() + c(d[0]) - carry(0) * two20));
        eval.add_constraint(
            last.clone() * (bal[1].1.clone() + c(d[1]) + carry(0) - carry(1) * two20),
        );
        eval.add_constraint(last * (bal[2].1.clone() + c(d[2]) + carry(1)));

        // Permutation inputs, by row kind.
        let zero16 = || -> [E::F; WIDTH] { std::array::from_fn(|_| E::F::zero()) };
        let tagged = |d: &[E::F], tag: u32| -> [E::F; WIDTH] {
            let mut t = zero16();
            for i in 0..8 {
                t[i] = d[i].clone();
            }
            t[8] = c(m31(tag));
            t
        };
        let absorb = |d: &[E::F]| -> [E::F; WIDTH] {
            let mut t = out_prev.clone();
            for (i, x) in d.iter().enumerate() {
                t[i] += x.clone();
            }
            t
        };
        let merkle = |cur_node: &[E::F]| -> [E::F; WIDTH] {
            let mut t = zero16();
            for i in 0..8 {
                let (a, b) = (cur_node[i].clone(), sib[i].clone());
                t[i] = a.clone() + bit.clone() * (b.clone() - a.clone());
                t[8 + i] = b.clone() + bit.clone() * (a - b);
            }
            t
        };
        let (nk_c, own_c, rho_c, rr_c, val_c, cm_c) =
            (cur(&nk), cur(&own), cur(&rho), cur(&rr), cur(&val), cur(&cm));
        let acc_c = cur(&acc);
        let out_prev_head: Vec<E::F> = out_prev[..8].to_vec();
        let targets: [(Kind, [E::F; WIDTH]); 10] = [
            (Kind::Owner, tagged(&nk_c, TAG_OWNER)),
            (Kind::Cm1, tagged(&own_c, TAG_NOTE)),
            (Kind::Cm2, absorb(&rho_c)),
            (Kind::Cm3, absorb(&rr_c)),
            (Kind::Cm4, absorb(&val_c)),
            (Kind::M1, merkle(&cm_c)),
            (Kind::MRest, merkle(&out_prev_head)),
            (Kind::Nf1, tagged(&nk_c, TAG_NULLIFIER)),
            (Kind::Nf2, absorb(&cm_c)),
            (Kind::Nf3, absorb(&acc_c)),
        ];
        for (kind, target) in targets {
            let sel = k(kind);
            for i in 0..WIDTH {
                eval.add_constraint(sel.clone() * (inp[i].clone() - target[i].clone()));
            }
        }
        // A claim row computes the cache tag of the key in the nk register.
        let claim = tagged(&nk_c, TAG_CACHE);
        for i in 0..WIDTH {
            eval.add_constraint(k_claim.clone() * (inp[i].clone() - claim[i].clone()));
        }
        // Outputs that must match registers or public values.
        for i in 0..8 {
            eval.add_constraint(k(Kind::Owner) * (own_c[i].clone() - out[i].clone()));
            eval.add_constraint(k(Kind::Cm4) * (cm_c[i].clone() - out[i].clone()));
            eval.add_constraint(pub_sel.clone() * (out[i].clone() - pubv[i].clone()));
        }
        eval
    }
}
