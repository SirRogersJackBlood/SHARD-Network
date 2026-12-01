package jam

import "errors"

// TreeDepth gives room for 2^32 notes.
const TreeDepth = 32

// zeros[l] is the root of an empty subtree of height l.
var zeros = func() (z [TreeDepth + 1][32]byte) {
	for l := 1; l <= TreeDepth; l++ {
		z[l] = nodeHash(z[l-1], z[l-1])
	}
	return
}()

func nodeHash(l, r [32]byte) [32]byte { return hash32("SHRD-jam-tree v1", l[:], r[:]) }

// Tree is an append-only Merkle tree of note commitments.
type Tree struct {
	levels [TreeDepth + 1][][32]byte // levels[0] are the leaves
}

// Size is the number of notes in the tree.
func (t *Tree) Size() uint64 { return uint64(len(t.levels[0])) }

func (t *Tree) node(l int, i uint64) [32]byte {
	if i < uint64(len(t.levels[l])) {
		return t.levels[l][i]
	}
	return zeros[l]
}

// Append adds a commitment and returns its position.
func (t *Tree) Append(cm [32]byte) uint64 {
	pos := t.Size()
	t.levels[0] = append(t.levels[0], cm)
	i := pos
	for l := 1; l <= TreeDepth; l++ {
		i /= 2
		h := nodeHash(t.node(l-1, 2*i), t.node(l-1, 2*i+1))
		if i < uint64(len(t.levels[l])) {
			t.levels[l][i] = h
		} else {
			t.levels[l] = append(t.levels[l], h)
		}
	}
	return pos
}

// Root of the tree (the empty tree has the all-zero-subtree root).
func (t *Tree) Root() [32]byte { return t.node(TreeDepth, 0) }

// Path is a membership proof for one leaf.
type Path struct {
	Position uint64              `json:"position"`
	Siblings [TreeDepth][32]byte `json:"siblings"`
}

// Path returns the membership path of the leaf at pos.
func (t *Tree) Path(pos uint64) (Path, error) {
	if pos >= t.Size() {
		return Path{}, errors.New("jam: no note at that position")
	}
	p := Path{Position: pos}
	i := pos
	for l := 0; l < TreeDepth; l++ {
		p.Siblings[l] = t.node(l, i^1)
		i /= 2
	}
	return p, nil
}

// Root recomputes the root a path leads to for leaf cm.
func (p Path) Root(cm [32]byte) [32]byte {
	h, i := cm, p.Position
	for l := 0; l < TreeDepth; l++ {
		if i%2 == 0 {
			h = nodeHash(h, p.Siblings[l])
		} else {
			h = nodeHash(p.Siblings[l], h)
		}
		i /= 2
	}
	return h
}
