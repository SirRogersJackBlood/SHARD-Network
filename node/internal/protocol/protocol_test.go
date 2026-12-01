package protocol

import (
	"bytes"
	"testing"
)

func TestEpochBindingSeparatesInputs(t *testing.T) {
	n := bytes.Repeat([]byte{1}, 32)
	pk := bytes.Repeat([]byte{2}, 32)
	a, err := EpochBinding(7, n, pk)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := EpochBinding(8, n, pk)
	pk2 := append([]byte(nil), pk...)
	pk2[0] ^= 1
	c, _ := EpochBinding(7, n, pk2)
	if bytes.Equal(a, b) || bytes.Equal(a, c) {
		t.Fatal("binding must change with epoch and identity key")
	}
	if _, err := EpochBinding(7, n[:31], pk); err == nil {
		t.Fatal("short nonce accepted")
	}
}

func TestNodeID(t *testing.T) {
	id := NodeID(bytes.Repeat([]byte{9}, 32))
	if len(id) != 16 {
		t.Fatalf("node id %q is not 16 hex characters", id)
	}
	if id == NodeID(bytes.Repeat([]byte{8}, 32)) {
		t.Fatal("different keys gave the same node id")
	}
}
