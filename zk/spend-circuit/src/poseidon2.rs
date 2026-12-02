//! Poseidon2 over M31, width 16: S-box x^5, 8 full rounds (4 + 4) and 14 partial rounds.
//!
//! This is the instance Plonky3 v0.8.0 ships as `default_mersenne31_poseidon2_16`: the same
//! round constants (`constants.rs`), the same external matrix (Plonky3's `MDSMat4` inside the
//! Poseidon2 `circ(2M4, M4, M4, M4)` layer) and the same internal diagonal
//! `[-2, 1, 2, 4, ..., 2^8, 2^10, 2^12, 2^13, 2^14, 2^15, 2^16]`. The test at the bottom checks
//! the published test vector, so a slip in any constant or matrix fails the build.
//!
//! The linear layers are generic so that exactly the same code computes the hash natively and
//! builds the circuit's constraints.

use std::ops::{Add, AddAssign, Mul, Sub};

use stwo::core::fields::m31::{BaseField, M31};

use crate::constants::{RC_EXTERNAL_FINAL, RC_EXTERNAL_INITIAL, RC_INTERNAL};

pub const WIDTH: usize = 16;
pub const HALF_FULL_ROUNDS: usize = 4;
pub const PARTIAL_ROUNDS: usize = 14;

/// S-boxes per permutation.
pub const SBOXES: usize = 2 * HALF_FULL_ROUNDS * WIDTH + PARTIAL_ROUNDS;

/// Committed columns per permutation: the input state, then for every S-box `x^2`, `x^3` and
/// `x^5` (where `x` is the S-box input). Each step is a product of two committed values, so every
/// constraint stays at degree 3 even when multiplied by the circuit's real-row selector (needed
/// for zero knowledge, see air.rs), which is the most Stwo 2.3.0's lifted commitment scheme
/// supports. Everything else is linear in these.
pub const PERM_COLUMNS: usize = WIDTH + 3 * SBOXES;

/// Anything that supports the operations a linear layer needs: field elements and the
/// constraint framework's symbolic values alike.
pub trait Linear:
    Clone + Add<Output = Self> + Sub<Output = Self> + AddAssign + Mul<BaseField, Output = Self>
{
}
impl<T> Linear for T where
    T: Clone + Add<Output = T> + Sub<Output = T> + AddAssign + Mul<BaseField, Output = T>
{
}

pub fn m31(x: u32) -> M31 {
    M31::from_u32_unchecked(x % 0x7fff_ffff)
}

pub(crate) fn rc_initial(round: usize, i: usize) -> M31 {
    m31(RC_EXTERNAL_INITIAL[round][i])
}
pub(crate) fn rc_final(round: usize, i: usize) -> M31 {
    m31(RC_EXTERNAL_FINAL[round][i])
}
pub(crate) fn rc_internal(round: usize) -> M31 {
    m31(RC_INTERNAL[round])
}

/// Plonky3's `MDSMat4`: rows [2 3 1 1], [1 2 3 1], [1 1 2 3], [3 1 1 2].
fn m4<F: Linear>(x: [F; 4]) -> [F; 4] {
    let t01 = x[0].clone() + x[1].clone();
    let t23 = x[2].clone() + x[3].clone();
    let t0123 = t01.clone() + t23.clone();
    let t01123 = t0123.clone() + x[1].clone();
    let t01233 = t0123 + x[3].clone();
    let y3 = t01233.clone() + x[0].clone() + x[0].clone();
    let y1 = t01123.clone() + x[2].clone() + x[2].clone();
    let y0 = t01123 + t01;
    let y2 = t01233 + t23;
    [y0, y1, y2, y3]
}

/// The external layer `circ(2M4, M4, M4, M4)`.
pub fn external_linear<F: Linear>(s: &mut [F; WIDTH]) {
    for c in 0..4 {
        let y = m4([
            s[4 * c].clone(),
            s[4 * c + 1].clone(),
            s[4 * c + 2].clone(),
            s[4 * c + 3].clone(),
        ]);
        for (k, v) in y.into_iter().enumerate() {
            s[4 * c + k] = v;
        }
    }
    let sums: [F; 4] = std::array::from_fn(|k| {
        s[k].clone() + s[k + 4].clone() + s[k + 8].clone() + s[k + 12].clone()
    });
    for (i, v) in s.iter_mut().enumerate() {
        *v += sums[i % 4].clone();
    }
}

/// Internal diagonal minus one: the internal layer is `J + diag(d)`, i.e. `y_i = sum + d_i x_i`.
fn internal_diag() -> [M31; WIDTH] {
    const SHIFTS: [u32; 15] = [0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 12, 13, 14, 15, 16];
    let mut d = [M31::from_u32_unchecked(0); WIDTH];
    d[0] = M31::from_u32_unchecked(0x7fff_ffff - 2); // -2
    for i in 1..WIDTH {
        d[i] = M31::from_u32_unchecked(1 << SHIFTS[i - 1]);
    }
    d
}

pub fn internal_linear<F: Linear>(s: &mut [F; WIDTH]) {
    let d = internal_diag();
    let sum = s[1..].iter().cloned().fold(s[0].clone(), |a, b| a + b);
    for i in 0..WIDTH {
        s[i] = sum.clone() + s[i].clone() * d[i];
    }
}

/// x^5, recording x^2, x^3 and x^5 as committed columns.
fn sbox(x: M31, cols: &mut Vec<M31>) -> M31 {
    let x2 = x * x;
    let x3 = x2 * x;
    let y = x2 * x3;
    cols.push(x2);
    cols.push(x3);
    cols.push(y);
    y
}

/// The permutation, returning every committed column (input first) and the output state.
pub fn permute_with_columns(input: [M31; WIDTH]) -> (Vec<M31>, [M31; WIDTH]) {
    let mut cols = Vec::with_capacity(PERM_COLUMNS);
    cols.extend_from_slice(&input);
    let mut s = input;
    external_linear(&mut s);
    for r in 0..HALF_FULL_ROUNDS {
        for i in 0..WIDTH {
            s[i] = sbox(s[i] + rc_initial(r, i), &mut cols);
        }
        external_linear(&mut s);
    }
    for r in 0..PARTIAL_ROUNDS {
        s[0] = sbox(s[0] + rc_internal(r), &mut cols);
        internal_linear(&mut s);
    }
    for r in 0..HALF_FULL_ROUNDS {
        for i in 0..WIDTH {
            s[i] = sbox(s[i] + rc_final(r, i), &mut cols);
        }
        external_linear(&mut s);
    }
    debug_assert_eq!(cols.len(), PERM_COLUMNS);
    (cols, s)
}

pub fn permute(input: [M31; WIDTH]) -> [M31; WIDTH] {
    permute_with_columns(input).1
}

#[cfg(test)]
mod tests {
    use super::*;

    /// Plonky3 v0.8.0 `test_default_mersenne31_poseidon2_width_16`.
    #[test]
    fn matches_plonky3_vector() {
        let input: [M31; 16] = std::array::from_fn(|i| m31(i as u32));
        let expected: [u32; 16] = [
            0x0b2c803a, 0x5b1ee4d1, 0x49c6b1e3, 0x2cdc280c, 0x310a60c8, 0x530a729e, 0x4e61bcb4,
            0x2e84d3c3, 0x58709c08, 0x7e82ac42, 0x2162bcef, 0x6d153ab6, 0x742cf0e3, 0x2f21632d,
            0x61adce1e, 0x1973d6f1,
        ];
        let out = permute(input);
        assert_eq!(out.map(|x| x.0), expected);
    }
}
