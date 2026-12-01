package redtailx

import (
	"errors"
	"fmt"
)

const (
	K = 4 // data shards
	M = 2 // parity shards
	N = K + M
)

// generator is the systematic N×K encoding matrix: the identity on top (data shards are the
// data itself) and a Cauchy matrix below. Every K×K submatrix of a systematic Cauchy matrix is
// invertible, so ANY K of the N shards rebuild the data.
//
// Parity row i, column j holds 1 / (x_i + y_j) with y_j = j and x_i = K + i.
var generator = func() [N][K]byte {
	var g [N][K]byte
	for i := 0; i < K; i++ {
		g[i][i] = 1
	}
	for i := 0; i < M; i++ {
		for j := 0; j < K; j++ {
			g[K+i][j] = gfInv(byte(K+i) ^ byte(j))
		}
	}
	return g
}()

// parityTables[i][j] multiplies by generator[K+i][j].
var parityTables = func() (t [M][K]*[256]byte) {
	for i := 0; i < M; i++ {
		for j := 0; j < K; j++ {
			t[i][j] = mulTable(generator[K+i][j])
		}
	}
	return
}()

// ShardSize is the size of each shard for a payload of n bytes: ceil(n / K).
func ShardSize(n int) int { return (n + K - 1) / K }

// split pads data with zeros to K·size bytes and cuts it into K data shards.
func split(data []byte) [][]byte {
	size := ShardSize(len(data))
	shards := make([][]byte, N)
	for i := 0; i < K; i++ {
		shards[i] = make([]byte, size)
		lo := i * size
		if lo < len(data) {
			copy(shards[i], data[lo:min(lo+size, len(data))])
		}
	}
	return shards
}

// encodeParity fills shards[K:] from shards[:K].
func encodeParity(shards [][]byte) {
	size := len(shards[0])
	d0, d1, d2, d3 := shards[0], shards[1], shards[2], shards[3]
	for i := 0; i < M; i++ {
		t0, t1, t2, t3 := parityTables[i][0], parityTables[i][1], parityTables[i][2], parityTables[i][3]
		p := make([]byte, size)
		for b := range p { // one pass over all four data shards
			p[b] = t0[d0[b]] ^ t1[d1[b]] ^ t2[d2[b]] ^ t3[d3[b]]
		}
		shards[K+i] = p
	}
}

// EncodeShards splits data into K data shards and computes M parity shards.
func EncodeShards(data []byte) [][]byte {
	shards := split(data)
	encodeParity(shards)
	return shards
}

// ErrTooFewShards means fewer than K shards were available.
var ErrTooFewShards = errors.New("redtailx: fewer than 4 of 6 shards available; data cannot be rebuilt")

// ReconstructShards fills in missing shards (nil entries) in place. All present shards must have
// the same length. It needs at least K shards.
func ReconstructShards(shards [][]byte) error {
	if len(shards) != N {
		return fmt.Errorf("redtailx: need %d shard slots, got %d", N, len(shards))
	}
	var have []int
	size := -1
	for i, s := range shards {
		if s == nil {
			continue
		}
		if size >= 0 && len(s) != size {
			return errors.New("redtailx: shards have different lengths")
		}
		size = len(s)
		have = append(have, i)
	}
	if len(have) < K {
		return ErrTooFewShards
	}
	if len(have) == N {
		return nil
	}
	missingData := false
	for i := 0; i < K; i++ {
		if shards[i] == nil {
			missingData = true
		}
	}
	if missingData {
		// Rebuild the data shards from the first K available rows: data = inv(Sub) · available.
		rows := have[:K]
		sub := make([][]byte, K)
		for r, idx := range rows {
			sub[r] = generator[idx][:]
		}
		inv, ok := invertMatrix(sub)
		if !ok {
			return errors.New("redtailx: internal error: singular submatrix")
		}
		for i := 0; i < K; i++ {
			if shards[i] != nil {
				continue
			}
			out := make([]byte, size)
			for r, idx := range rows {
				if c := inv[i][r]; c != 0 {
					t, src := mulTable(c), shards[idx]
					for b := 0; b < size; b++ {
						out[b] ^= t[src[b]]
					}
				}
			}
			shards[i] = out
		}
	}
	// Recompute any missing parity from the (now complete) data shards.
	if shards[K] == nil || shards[K+1] == nil {
		full := append([][]byte(nil), shards...)
		encodeParity(full)
		for i := K; i < N; i++ {
			if shards[i] == nil {
				shards[i] = full[i]
			}
		}
	}
	return nil
}

// JoinShards concatenates the data shards and trims padding to n bytes.
func JoinShards(shards [][]byte, n int) ([]byte, error) {
	out := make([]byte, 0, n)
	for i := 0; i < K; i++ {
		if shards[i] == nil {
			return nil, errors.New("redtailx: data shard missing; reconstruct first")
		}
		out = append(out, shards[i]...)
	}
	if n > len(out) {
		return nil, errors.New("redtailx: data length larger than shards")
	}
	return out[:n], nil
}
