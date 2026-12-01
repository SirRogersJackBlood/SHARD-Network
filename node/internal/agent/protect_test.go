package agent

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestSeedProtectionRoundTrip(t *testing.T) {
	seed := bytes.Repeat([]byte{0x5a}, 32)
	p, err := protectSeed(seed)
	if err != nil {
		t.Fatal(err)
	}
	if seedProtection == "dpapi-user" && bytes.Contains(p, seed) {
		t.Fatal("DPAPI output contains the plaintext seed")
	}
	got, err := unprotectSeed(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, seed) {
		t.Fatal("round trip changed the seed")
	}
}

func TestStateSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if _, err := Load(path); err == nil {
		t.Fatal("missing state should be an error")
	}
	s := &State{NodeID: "abc", IdentityPK: []byte{1, 2, 3}, LastEpoch: 9}
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || got.NodeID != "abc" || got.LastEpoch != 9 || !bytes.Equal(got.IdentityPK, s.IdentityPK) {
		t.Fatalf("round trip: %+v %v", got, err)
	}
}
