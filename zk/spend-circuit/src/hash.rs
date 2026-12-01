//! The private-transfer hashes, all built on the Poseidon2 permutation.
//!
//! A digest is 8 M31 elements (248 bits). Encoded as bytes it is 8 little-endian u32 words,
//! each below 2^31 - 1, so it fits the 32-byte fields the node software already uses.
//!
//! | Hash | Definition |
//! |---|---|
//! | owner tag | `P([nk | 1, 0 x7])[0..8]` |
//! | note commitment | sponge, tag 2: absorb `owner`, `rho`, `r`, `[v0, v1, v2, 0 x5]` |
//! | nullifier | sponge, tag 3: absorb `nk`, `cm`, `[pos_lo, pos_hi, 0 x6]` |
//! | tree node | `P([left | right])[0..8]` |
//! | cache tag | `P([ck | 4, 0 x7])[0..8]` |
//!
//! The sponge has rate 8 and capacity 8; the domain tag sits in the first capacity element and
//! every input has a fixed length, so no padding is needed. `v0..v2` are the 20-bit limbs of the
//! value (values are below 2^60), and `pos_lo`, `pos_hi` the 16-bit halves of the note's tree
//! position. Putting the position in the nullifier means two notes that happen to share every
//! field still have different nullifiers, so a sender cannot plant a duplicate note that the
//! recipient could only spend once.

use stwo::core::fields::m31::M31;

use crate::poseidon2::{m31, permute, WIDTH};

pub type Digest = [M31; 8];

pub const TAG_OWNER: u32 = 1;
pub const TAG_NOTE: u32 = 2;
pub const TAG_NULLIFIER: u32 = 3;
pub const TAG_CACHE: u32 = 4;

pub const TREE_DEPTH: usize = 32;
pub const VALUE_LIMB_BITS: u32 = 20;
pub const VALUE_LIMBS: usize = 3;
/// Largest value a note may hold, exclusive (2^60 base units).
pub const VALUE_BOUND: u64 = 1 << (VALUE_LIMB_BITS as u64 * VALUE_LIMBS as u64);

pub const ZERO: Digest = [M31::from_u32_unchecked(0); 8];

fn zero16() -> [M31; WIDTH] {
    [M31::from_u32_unchecked(0); WIDTH]
}

fn head(s: &[M31; WIDTH]) -> Digest {
    std::array::from_fn(|i| s[i])
}

fn absorb(s: &mut [M31; WIDTH], block: &[M31]) {
    for (i, x) in block.iter().enumerate() {
        s[i] += *x;
    }
    *s = permute(*s);
}

/// Start a sponge: the first block in the rate, the tag in the capacity.
fn start(block: &Digest, tag: u32) -> [M31; WIDTH] {
    let mut s = zero16();
    s[..8].copy_from_slice(block);
    s[8] = m31(tag);
    permute(s)
}

pub fn value_limbs(v: u64) -> [M31; VALUE_LIMBS] {
    assert!(v < VALUE_BOUND, "value out of range");
    let mask = (1u64 << VALUE_LIMB_BITS) - 1;
    std::array::from_fn(|k| m31(((v >> (VALUE_LIMB_BITS as usize * k)) & mask) as u32))
}

pub fn position_limbs(pos: u64) -> [M31; 2] {
    assert!(pos < 1 << TREE_DEPTH, "position out of range");
    [m31((pos & 0xffff) as u32), m31((pos >> 16) as u32)]
}

pub fn owner_tag(nk: &Digest) -> Digest {
    head(&start(nk, TAG_OWNER))
}

/// The public tag of a Blackfrost cache; only the holder of the cache key `ck` can claim it.
pub fn cache_tag(ck: &Digest) -> Digest {
    head(&start(ck, TAG_CACHE))
}

pub fn note_commitment(value: u64, owner: &Digest, rho: &Digest, r: &Digest) -> Digest {
    let mut s = start(owner, TAG_NOTE);
    absorb(&mut s, rho);
    absorb(&mut s, r);
    absorb(&mut s, &value_limbs(value));
    head(&s)
}

pub fn nullifier(nk: &Digest, cm: &Digest, position: u64) -> Digest {
    let mut s = start(nk, TAG_NULLIFIER);
    absorb(&mut s, cm);
    absorb(&mut s, &position_limbs(position));
    head(&s)
}

pub fn node(left: &Digest, right: &Digest) -> Digest {
    let mut s = zero16();
    s[..8].copy_from_slice(left);
    s[8..].copy_from_slice(right);
    head(&permute(s))
}

/// Root reached from a leaf at `position` with the given siblings, leaf level first.
pub fn merkle_root(leaf: &Digest, position: u64, siblings: &[Digest; TREE_DEPTH]) -> Digest {
    let mut cur = *leaf;
    for (level, sib) in siblings.iter().enumerate() {
        cur = if (position >> level) & 1 == 0 {
            node(&cur, sib)
        } else {
            node(sib, &cur)
        };
    }
    cur
}

/// Roots of empty subtrees: `zeros[0]` is the empty leaf (all zero), `zeros[l]` has height l.
pub fn empty_roots() -> [Digest; TREE_DEPTH + 1] {
    let mut z = [ZERO; TREE_DEPTH + 1];
    for l in 1..=TREE_DEPTH {
        z[l] = node(&z[l - 1], &z[l - 1]);
    }
    z
}

pub fn to_bytes(d: &Digest) -> [u8; 32] {
    let mut b = [0u8; 32];
    for (i, x) in d.iter().enumerate() {
        b[4 * i..4 * i + 4].copy_from_slice(&x.0.to_le_bytes());
    }
    b
}

/// Parse 32 bytes as a digest; every word must already be a canonical field element.
pub fn from_bytes(b: &[u8]) -> Result<Digest, String> {
    if b.len() != 32 {
        return Err(format!("digest must be 32 bytes, got {}", b.len()));
    }
    let mut d = ZERO;
    for i in 0..8 {
        let w = u32::from_le_bytes(b[4 * i..4 * i + 4].try_into().unwrap());
        if w >= 0x7fff_ffff {
            return Err("digest word is not a canonical M31 element".into());
        }
        d[i] = M31::from_u32_unchecked(w);
    }
    Ok(d)
}

pub fn to_hex(d: &Digest) -> String {
    to_bytes(d).iter().map(|b| format!("{b:02x}")).collect()
}

pub fn from_hex(s: &str) -> Result<Digest, String> {
    if s.len() != 64 || !s.is_ascii() {
        return Err("digest must be 64 hex characters".into());
    }
    let bytes: Result<Vec<u8>, _> =
        (0..32).map(|i| u8::from_str_radix(&s[2 * i..2 * i + 2], 16)).collect();
    from_bytes(&bytes.map_err(|e| e.to_string())?)
}
