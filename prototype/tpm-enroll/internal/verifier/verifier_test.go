package verifier

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// chain builds root -> intermediate -> EK certificate, mimicking a TPM vendor PKI: the EK
// certificate has an empty subject and a critical SAN, as the TCG EK profile requires.
func chain(t *testing.T) (root, inter, ek *x509.Certificate, ekKey *rsa.PrivateKey) {
	t.Helper()
	mk := func(tmpl, parent *x509.Certificate, pub, signer any) *x509.Certificate {
		der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
		if err != nil {
			t.Fatal(err)
		}
		c, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	key := func() *rsa.PrivateKey {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	now := time.Now()
	rk, ik := key(), key()
	ekKey = key()
	rt := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test TPM Root"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign}
	root = mk(rt, rt, &rk.PublicKey, rk)
	it := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "Test TPM EK Intermediate"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign}
	inter = mk(it, root, &ik.PublicKey, rk)

	// SAN with a directoryName holding TPM manufacturer attributes, marked critical.
	san, err := asn1.Marshal([]asn1.RawValue{{Class: 2, Tag: 4, IsCompound: true,
		Bytes: mustMarshal(t, pkix.RDNSequence{{{Type: asn1.ObjectIdentifier{2, 23, 133, 2, 1}, Value: "id:494E5443"}}})}})
	if err != nil {
		t.Fatal(err)
	}
	et := &x509.Certificate{SerialNumber: big.NewInt(3), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		KeyUsage:        x509.KeyUsageKeyEncipherment,
		ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 17}, Critical: true, Value: san}}}
	ek = mk(et, inter, &ekKey.PublicKey, ik)
	return
}

func mustMarshal(t *testing.T, v any) []byte {
	b, err := asn1.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func load(t *testing.T, certs ...*x509.Certificate) *Verifier {
	t.Helper()
	dir := t.TempDir()
	allow := filepath.Join(dir, "allowlist.json")
	os.WriteFile(allow, []byte(`{"version":1,"vendors":[{"name":"Intel PTT","tcg_vendor_id":"INTC","kind":"firmware"}],
		"excluded":[{"name":"VMware","tcg_vendor_id":"VMW","kind":"virtual"}]}`), 0o644)
	roots := filepath.Join(dir, "roots")
	os.Mkdir(roots, 0o755)
	for i, c := range certs {
		pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})
		os.WriteFile(filepath.Join(roots, string(rune('a'+i))+".pem"), pemBytes, 0o644)
	}
	v, err := Load(allow, roots)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEKChainVerifies(t *testing.T) {
	root, inter, ek, ekKey := chain(t)
	v := load(t, root, inter)
	got := v.CheckEKCertificate(ek, &ekKey.PublicKey)
	if !got.ChainVerified || !got.KeyMatches {
		t.Fatalf("expected verified chain and key match, got %+v", got)
	}
}

func TestEKChainNeedsTheRoot(t *testing.T) {
	_, inter, ek, ekKey := chain(t)
	otherRoot, _, _, _ := chain(t)
	v := load(t, otherRoot, inter)
	if got := v.CheckEKCertificate(ek, &ekKey.PublicKey); got.ChainVerified {
		t.Fatal("chain verified against the wrong root")
	}
}

func TestEKCertForDifferentKeyIsRejected(t *testing.T) {
	root, inter, ek, _ := chain(t)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	v := load(t, root, inter)
	if got := v.CheckEKCertificate(ek, &other.PublicKey); got.KeyMatches {
		t.Fatal("certificate accepted for a different EK")
	}
}

func TestNoRootsLoaded(t *testing.T) {
	_, _, ek, ekKey := chain(t)
	v := load(t)
	got := v.CheckEKCertificate(ek, &ekKey.PublicKey)
	if got.ChainVerified || len(got.Problems) == 0 {
		t.Fatalf("expected a 'no roots' problem, got %+v", got)
	}
}

func TestVendorCheck(t *testing.T) {
	v := load(t)
	if c := v.CheckVendor("INTC"); !c.Listed || c.Excluded {
		t.Errorf("INTC: %+v", c)
	}
	if c := v.CheckVendor("VMW\x00"); !c.Excluded {
		t.Errorf("VMW: %+v", c)
	}
	if c := v.CheckVendor("XXXX"); c.Listed || c.Excluded {
		t.Errorf("unknown: %+v", c)
	}
}

func TestOneIdentityPerEK(t *testing.T) {
	_, _, _, ekKey := chain(t)
	v := load(t)
	if err := v.Register(&ekKey.PublicKey, "aa"); err != nil {
		t.Fatal(err)
	}
	if err := v.Register(&ekKey.PublicKey, "aa"); err != nil {
		t.Errorf("re-registering the same identity should be idempotent: %v", err)
	}
	if err := v.Register(&ekKey.PublicKey, "bb"); err == nil {
		t.Error("second identity accepted for the same EK")
	}
}

func TestActivationCompare(t *testing.T) {
	if CheckActivation(nil, nil) {
		t.Error("empty secret accepted")
	}
	if CheckActivation([]byte{1, 2}, []byte{1, 3}) {
		t.Error("wrong secret accepted")
	}
	if !CheckActivation([]byte{1, 2}, []byte{1, 2}) {
		t.Error("right secret rejected")
	}
}
