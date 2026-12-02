package verifier

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func selfSigned(t *testing.T, name string) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return c, key
}

func ekSignedBy(t *testing.T, root *x509.Certificate, rootKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PublicKey) {
	t.Helper()
	ek, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "EK"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, root, &ek.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return c, &ek.PublicKey
}

// Audit finding: the vendor must come from the EK chain, not from the TPM's own report.
func TestEKChainNamesTheVendor(t *testing.T) {
	dir := t.TempDir()
	write := func(vendor string, c *x509.Certificate) {
		if err := os.MkdirAll(filepath.Join(dir, vendor), 0o755); err != nil {
			t.Fatal(err)
		}
		pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw})
		if err := os.WriteFile(filepath.Join(dir, vendor, "root.crt"), pemBytes, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	intelRoot, intelKey := selfSigned(t, "Intel test root")
	amdRoot, amdKey := selfSigned(t, "AMD test root")
	write("INTC", intelRoot)
	write("AMD", amdRoot)
	allow := filepath.Join(dir, "allowlist.json")
	os.WriteFile(allow, []byte(`{"version":1,"vendors":[]}`), 0o644)
	v, err := Load(allow, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		root   *x509.Certificate
		key    *ecdsa.PrivateKey
		vendor string
	}{{intelRoot, intelKey, "INTC"}, {amdRoot, amdKey, "AMD"}} {
		cert, pub := ekSignedBy(t, tc.root, tc.key)
		check := v.CheckEKCertificate(cert, pub)
		if !check.ChainVerified || check.Vendor != tc.vendor {
			t.Fatalf("EK under %s root: verified %v, vendor %q, problems %v", tc.vendor, check.ChainVerified, check.Vendor, check.Problems)
		}
	}
}
