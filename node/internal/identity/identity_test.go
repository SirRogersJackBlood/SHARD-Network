package identity

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func seed(b byte) []byte { return bytes.Repeat([]byte{b}, SeedLen) }

func TestDeriveIsDeterministicAndSeparated(t *testing.T) {
	p1, _, err := Derive(seed(1), "node", 0)
	if err != nil {
		t.Fatal(err)
	}
	p2, _, _ := Derive(seed(1), "node", 0)
	p3, _, _ := Derive(seed(1), "node", 1)
	p4, _, _ := Derive(seed(2), "node", 0)
	b1, _ := PublicBytes(p1)
	b2, _ := PublicBytes(p2)
	b3, _ := PublicBytes(p3)
	b4, _ := PublicBytes(p4)
	if len(b1) != 32 {
		t.Fatalf("public key is %d bytes, want 32", len(b1))
	}
	if !bytes.Equal(b1, b2) {
		t.Error("same inputs gave different keys")
	}
	if bytes.Equal(b1, b3) || bytes.Equal(b1, b4) {
		t.Error("different inputs gave the same key")
	}
}

// The length prefix must stop ("ab", index) and ("a", ...) style inputs from colliding.
func TestAccountEncodingIsUnambiguous(t *testing.T) {
	a, _ := SeedMaterial(seed(1), "ab", 0)
	b, _ := SeedMaterial(seed(1), "a", 0x62<<56)
	if bytes.Equal(a, b) {
		t.Fatal("account/index encoding is ambiguous")
	}
}

func TestBindingData(t *testing.T) {
	n := bytes.Repeat([]byte{7}, NonceLen)
	pk := bytes.Repeat([]byte{9}, 32)
	a, err := BindingData(n, pk)
	if err != nil {
		t.Fatal(err)
	}
	pk[0] ^= 1
	b, _ := BindingData(n, pk)
	if bytes.Equal(a, b) {
		t.Error("binding does not depend on the public key")
	}
	if _, err := BindingData(n[:31], pk); err == nil {
		t.Error("short nonce accepted")
	}
}

func TestPossession(t *testing.T) {
	if testing.Short() {
		t.Skip("SLH-DSA-128s signing is slow")
	}
	pub, priv, err := Derive(seed(3), "node", 0)
	if err != nil {
		t.Fatal(err)
	}
	n := bytes.Repeat([]byte{5}, NonceLen)
	sig, err := ProvePossession(&priv, rand.Reader, n)
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) != 7856 {
		t.Errorf("signature is %d bytes, want 7856", len(sig))
	}
	if !CheckPossession(&pub, n, sig) {
		t.Error("valid signature rejected")
	}
	n[0] ^= 1
	if CheckPossession(&pub, n, sig) {
		t.Error("signature accepted for a different nonce")
	}
}
