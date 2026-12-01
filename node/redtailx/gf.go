// Package redtailx implements RedTail-X, SHARD's 4+2 erasure code for data availability.
//
// Data is split into K=4 data shards and M=2 parity shards. Any 4 of the 6 shards rebuild the
// data. Each shard is committed to by a Merkle root over fixed-size chunks, so a corrupted shard
// is detected and treated as missing, and a node can prove it still stores a shard by answering
// a chunk challenge.
//
// RedTail-X provides AVAILABILITY ONLY. Parity shards are linear functions of the data and leak
// it; anything secret must be encrypted before it is encoded (docs/data-availability.md).
//
// This is a fresh SHARD implementation. It is not byte-compatible with earlier RedTail-X code.
package redtailx

// Field: GF(2^8) with the primitive polynomial x^8 + x^4 + x^3 + x^2 + 1 (0x11D) and
// generator 2, the usual choice for Reed-Solomon codes.
const fieldPoly = 0x11D

// The tables are built by a variable initialiser, not init(): Go runs package variable
// initialisers (such as the generator matrix, which needs these tables) before init functions.
var gfExp, gfLog = buildTables()

func buildTables() (exp [512]byte, log [256]byte) {
	x := 1
	for i := 0; i < 255; i++ {
		exp[i] = byte(x)
		log[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= fieldPoly
		}
	}
	for i := 255; i < 512; i++ {
		exp[i] = exp[i-255]
	}
	return
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func gfInv(a byte) byte {
	if a == 0 {
		panic("redtailx: inverse of zero")
	}
	return gfExp[255-int(gfLog[a])]
}

// mulTable returns a 256-entry table of c·x, so the inner encode loop is one lookup per byte.
func mulTable(c byte) *[256]byte {
	var t [256]byte
	for x := 0; x < 256; x++ {
		t[x] = gfMul(c, byte(x))
	}
	return &t
}

// invertMatrix inverts an n×n matrix over GF(2^8) by Gauss–Jordan elimination.
func invertMatrix(m [][]byte) ([][]byte, bool) {
	n := len(m)
	a := make([][]byte, n)
	for i := range m {
		a[i] = make([]byte, 2*n)
		copy(a[i], m[i])
		a[i][n+i] = 1
	}
	for col := 0; col < n; col++ {
		pivot := -1
		for r := col; r < n; r++ {
			if a[r][col] != 0 {
				pivot = r
				break
			}
		}
		if pivot < 0 {
			return nil, false
		}
		a[col], a[pivot] = a[pivot], a[col]
		inv := gfInv(a[col][col])
		for c := range a[col] {
			a[col][c] = gfMul(a[col][c], inv)
		}
		for r := 0; r < n; r++ {
			if r == col || a[r][col] == 0 {
				continue
			}
			f := a[r][col]
			for c := range a[r] {
				a[r][c] ^= gfMul(f, a[col][c])
			}
		}
	}
	out := make([][]byte, n)
	for i := range a {
		out[i] = append([]byte(nil), a[i][n:]...)
	}
	return out, true
}
