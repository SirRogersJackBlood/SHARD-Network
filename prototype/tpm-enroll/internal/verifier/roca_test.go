package verifier

import (
	"crypto/rand"
	"crypto/rsa"
	"math/big"
	"testing"
)

// rocaLike builds a modulus with the ROCA structure: a product of two values of the form
// k·M + (65537^a mod M). Primality does not matter for the fingerprint.
func rocaLike(t *testing.T) *big.Int {
	t.Helper()
	m := big.NewInt(1)
	for _, q := range rocaPrimes {
		m.Mul(m, big.NewInt(q))
	}
	g := big.NewInt(65537)
	factor := func() *big.Int {
		a, _ := rand.Int(rand.Reader, big.NewInt(1<<20))
		k, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 900))
		return new(big.Int).Add(new(big.Int).Mul(k, m), new(big.Int).Exp(g, a, m))
	}
	return new(big.Int).Mul(factor(), factor())
}

func TestROCAFingerprintDetected(t *testing.T) {
	for range 20 {
		if !HasROCAFingerprint(&rsa.PublicKey{N: rocaLike(t), E: 65537}) {
			t.Fatal("ROCA-structured modulus not detected")
		}
	}
}

func TestROCAFingerprintRandomKeys(t *testing.T) {
	for range 5 {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		if HasROCAFingerprint(&k.PublicKey) {
			t.Fatal("ordinary RSA key flagged as ROCA")
		}
	}
}
