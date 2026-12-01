package redtailx

import (
	"crypto/sha3"
	"encoding/binary"
	"errors"
)

// ChunkSize is the Merkle leaf size. Storage challenges ask for one chunk and its path.
const ChunkSize = 1024

const (
	leafLabel  = "SHRD-rtx-leaf v1"
	nodeLabel  = "SHRD-rtx-node v1"
	emptyLabel = "SHRD-rtx-empty v1"
)

// Hash is a 32-byte SHAKE256 digest.
type Hash [32]byte

func shake(parts ...[]byte) Hash {
	h := sha3.NewSHAKE256()
	for _, p := range parts {
		h.Write(p)
	}
	var out Hash
	h.Read(out[:])
	return out
}

func u32(v int) []byte { return binary.BigEndian.AppendUint32(nil, uint32(v)) }

// leafHash = SHAKE256("SHRD-rtx-leaf v1" ‖ u32be(index) ‖ chunk). The index stops chunks from
// being swapped around without changing the root.
func leafHash(index int, chunk []byte) Hash { return shake([]byte(leafLabel), u32(index), chunk) }

func nodeHash(l, r Hash) Hash { return shake([]byte(nodeLabel), l[:], r[:]) }

// Chunks returns the number of chunks in a shard of the given size.
func Chunks(shardSize int) int { return (shardSize + ChunkSize - 1) / ChunkSize }

func chunk(shard []byte, i int) []byte {
	return shard[i*ChunkSize : min((i+1)*ChunkSize, len(shard))]
}

// levels builds every level of the tree, leaves first. An odd node at the end of a level is
// carried up unchanged (never duplicated), so each tree shape has exactly one root.
func levels(shard []byte) [][]Hash {
	n := Chunks(len(shard))
	if n == 0 {
		return nil
	}
	lvl := make([]Hash, n)
	for i := range lvl {
		lvl[i] = leafHash(i, chunk(shard, i))
	}
	out := [][]Hash{lvl}
	for len(lvl) > 1 {
		next := make([]Hash, 0, (len(lvl)+1)/2)
		for i := 0; i < len(lvl); i += 2 {
			if i+1 < len(lvl) {
				next = append(next, nodeHash(lvl[i], lvl[i+1]))
			} else {
				next = append(next, lvl[i])
			}
		}
		out = append(out, next)
		lvl = next
	}
	return out
}

// ShardRoot is the Merkle root of a shard's chunks. An empty shard has a fixed root.
func ShardRoot(shard []byte) Hash {
	l := levels(shard)
	if l == nil {
		return shake([]byte(emptyLabel))
	}
	return l[len(l)-1][0]
}

// Proof shows that one chunk belongs to a shard root.
type Proof struct {
	Index    int    `json:"index"`
	Chunks   int    `json:"chunks"`
	Siblings []Hash `json:"siblings"`
}

// Prove returns the chunk at index and its Merkle path.
func Prove(shard []byte, index int) ([]byte, Proof, error) {
	n := Chunks(len(shard))
	if index < 0 || index >= n {
		return nil, Proof{}, errors.New("redtailx: chunk index out of range")
	}
	p := Proof{Index: index, Chunks: n}
	i := index
	for _, lvl := range levels(shard) {
		if len(lvl) == 1 {
			break
		}
		if sib := i ^ 1; sib < len(lvl) {
			p.Siblings = append(p.Siblings, lvl[sib])
		}
		i /= 2
	}
	return chunk(shard, index), p, nil
}

// VerifyChunk checks a chunk against a shard root. It also checks the chunk has the length its
// position implies, so a short or padded answer to a challenge is rejected.
func VerifyChunk(root Hash, shardSize int, chunkData []byte, p Proof) bool {
	n := Chunks(shardSize)
	if p.Chunks != n || p.Index < 0 || p.Index >= n {
		return false
	}
	want := ChunkSize
	if p.Index == n-1 {
		want = shardSize - (n-1)*ChunkSize
	}
	if len(chunkData) != want {
		return false
	}
	h := leafHash(p.Index, chunkData)
	i, width, used := p.Index, n, 0
	for width > 1 {
		if sib := i ^ 1; sib < width {
			if used >= len(p.Siblings) {
				return false
			}
			if i%2 == 0 {
				h = nodeHash(h, p.Siblings[used])
			} else {
				h = nodeHash(p.Siblings[used], h)
			}
			used++
		}
		i /= 2
		width = (width + 1) / 2
	}
	return used == len(p.Siblings) && h == root
}
