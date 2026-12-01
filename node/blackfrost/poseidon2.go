package blackfrost

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
)

// The private-transfer hashes, matching zk/spend-circuit/src/hash.rs exactly (checked against
// that crate's test vectors in testdata/spend_vectors.json).
//
// A digest is 8 elements of the field M31 (integers mod 2^31 - 1), stored in a [32]byte as 8
// little-endian uint32 words. Every word must be below 2^31 - 1 ("canonical").
//
//	owner tag        P([nk | 1, 0 x7])[0..8]
//	note commitment  sponge, tag 2: absorb owner, rho, r, [v0, v1, v2, 0 x5]   (20-bit value limbs)
//	nullifier        sponge, tag 3: absorb nk, cm, [pos_lo, pos_hi, 0 x6]      (16-bit position halves)
//	tree node        P([left | right])[0..8]
//
// P is Poseidon2 over M31, width 16, the instance Plonky3 ships as its default.

const (
	p31 = 0x7fffffff

	tagOwner     = 1
	tagNote      = 2
	tagNullifier = 3
	tagCache     = 4

	valueLimbBits = 20
	// MaxNoteValue is the largest value a note can hold, plus one (2^60 base units).
	MaxNoteValue = uint64(1) << (3 * valueLimbBits)
)

func fadd(a, b uint32) uint32 {
	s := a + b
	if s >= p31 {
		s -= p31
	}
	return s
}

func fmul(a, b uint32) uint32 { return uint32(uint64(a) * uint64(b) % p31) }

func sbox(x uint32) uint32 {
	x2 := fmul(x, x)
	return fmul(fmul(x2, x2), x)
}

// m4 is Plonky3's MDSMat4: rows [2 3 1 1], [1 2 3 1], [1 1 2 3], [3 1 1 2].
func m4(x0, x1, x2, x3 uint32) (uint32, uint32, uint32, uint32) {
	t01 := fadd(x0, x1)
	t23 := fadd(x2, x3)
	t0123 := fadd(t01, t23)
	t01123 := fadd(t0123, x1)
	t01233 := fadd(t0123, x3)
	y3 := fadd(fadd(t01233, x0), x0)
	y1 := fadd(fadd(t01123, x2), x2)
	return fadd(t01123, t01), y1, fadd(t01233, t23), y3
}

func externalLinear(s *[16]uint32) {
	for c := 0; c < 16; c += 4 {
		s[c], s[c+1], s[c+2], s[c+3] = m4(s[c], s[c+1], s[c+2], s[c+3])
	}
	var sums [4]uint32
	for k := 0; k < 4; k++ {
		sums[k] = fadd(fadd(s[k], s[k+4]), fadd(s[k+8], s[k+12]))
	}
	for i := range s {
		s[i] = fadd(s[i], sums[i%4])
	}
}

// internalDiag is d in the internal layer y_i = sum + d_i x_i: [-2, 2^0..2^8, 2^10, 2^12..2^16].
var internalDiag = func() (d [16]uint32) {
	d[0] = p31 - 2
	for i, shift := range []uint{0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 12, 13, 14, 15, 16} {
		d[i+1] = 1 << shift
	}
	return
}()

func internalLinear(s *[16]uint32) {
	var sum uint32
	for _, x := range s {
		sum = fadd(sum, x)
	}
	for i := range s {
		s[i] = fadd(sum, fmul(internalDiag[i], s[i]))
	}
}

// permute is the Poseidon2 permutation: 4 full rounds, 14 partial rounds, 4 full rounds.
func permute(s [16]uint32) [16]uint32 {
	externalLinear(&s)
	for r := 0; r < 4; r++ {
		for i := range s {
			s[i] = sbox(fadd(s[i], rcExternalInitial[r][i]))
		}
		externalLinear(&s)
	}
	for r := 0; r < 14; r++ {
		s[0] = sbox(fadd(s[0], rcInternal[r]))
		internalLinear(&s)
	}
	for r := 0; r < 4; r++ {
		for i := range s {
			s[i] = sbox(fadd(s[i], rcExternalFinal[r][i]))
		}
		externalLinear(&s)
	}
	return s
}

func words(d [32]byte) (w [8]uint32) {
	for i := range w {
		w[i] = binary.LittleEndian.Uint32(d[4*i:])
	}
	return
}

func digest(s [16]uint32) (d [32]byte) {
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint32(d[4*i:], s[i])
	}
	return
}

// Canonical reports whether every word of d is a field element (below 2^31 - 1).
func Canonical(d [32]byte) bool {
	for _, w := range words(d) {
		if w >= p31 {
			return false
		}
	}
	return true
}

// ErrNotCanonical means a digest, key or note field is not 8 canonical field elements.
var ErrNotCanonical = errors.New("blackfrost: value is not 8 canonical field elements")

// digestFromBytes reduces 64 bytes (8 x uint64, little endian) to a canonical digest. The bias
// of reducing a 64-bit value mod 2^31 - 1 is about 2^-33 per word.
func digestFromBytes(b []byte) (d [32]byte) {
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint32(d[4*i:], uint32(binary.LittleEndian.Uint64(b[8*i:])%p31))
	}
	return
}

func randomDigest() ([32]byte, error) {
	var b [64]byte
	if _, err := rand.Read(b[:]); err != nil {
		return [32]byte{}, err
	}
	return digestFromBytes(b[:]), nil
}

func start(block [32]byte, tag uint32) [16]uint32 {
	var s [16]uint32
	w := words(block)
	copy(s[:8], w[:])
	s[8] = tag
	return permute(s)
}

func absorb(s [16]uint32, block []uint32) [16]uint32 {
	for i, x := range block {
		s[i] = fadd(s[i], x)
	}
	return permute(s)
}

func valueLimbs(v uint64) []uint32 {
	const mask = 1<<valueLimbBits - 1
	return []uint32{uint32(v & mask), uint32(v >> valueLimbBits & mask), uint32(v >> (2 * valueLimbBits) & mask)}
}

// CacheTag is the public tag of a cache whose secret key is ck.
func CacheTag(ck [32]byte) [32]byte { return digest(start(ck, tagCache)) }

// OwnerTag is public (part of the address) and binds notes to the nullifier key nk.
func OwnerTag(nk [32]byte) [32]byte { return digest(start(nk, tagOwner)) }

func noteCommitment(value uint64, owner, rho, r [32]byte) [32]byte {
	s := start(owner, tagNote)
	w := words(rho)
	s = absorb(s, w[:])
	w = words(r)
	s = absorb(s, w[:])
	return digest(absorb(s, valueLimbs(value)))
}

// Nullifier marks the note at position with commitment cm as spent. Only the holder of nk can
// compute it, and it cannot be linked to the note. The position makes two notes with identical
// contents still have different nullifiers.
func Nullifier(nk, cm [32]byte, position uint64) [32]byte {
	s := start(nk, tagNullifier)
	w := words(cm)
	s = absorb(s, w[:])
	return digest(absorb(s, []uint32{uint32(position & 0xffff), uint32(position >> 16 & 0xffff)}))
}

func nodeHash(l, r [32]byte) [32]byte {
	var s [16]uint32
	wl, wr := words(l), words(r)
	copy(s[:8], wl[:])
	copy(s[8:], wr[:])
	return digest(permute(s))
}
