package verifier

import (
	"crypto/rsa"
	"math/big"
)

// ROCA (CVE-2017-15361): Infineon's RSA key generation produced primes of the form
// p = k·M + (65537^a mod M), with M a primorial. Such moduli satisfy
// N mod q ∈ ⟨65537 mod q⟩ for every small prime q dividing M, and their factors can be
// recovered from the public key. A random modulus passes this test with negligible
// probability once enough primes are checked.
//
// See Nemec et al., "The Return of Coppersmith's Attack", ACM CCS 2017.
var rocaPrimes = []int64{
	3, 5, 7, 11, 13, 17, 19, 23, 29, 31, 37, 41, 43, 47, 53, 59, 61, 67, 71, 73, 79, 83, 89,
	97, 101, 103, 107, 109, 113, 127, 131, 137, 139, 149, 151, 157, 163, 167,
}

// rocaSubgroups[i] is the set {65537^j mod rocaPrimes[i]}.
var rocaSubgroups = func() []map[int64]bool {
	out := make([]map[int64]bool, len(rocaPrimes))
	for i, q := range rocaPrimes {
		set := map[int64]bool{}
		g := 65537 % q
		for x := int64(1); !set[x]; x = x * g % q {
			set[x] = true
		}
		out[i] = set
	}
	return out
}()

// HasROCAFingerprint reports whether an RSA public key has the structure of a key from the
// vulnerable Infineon library. Such an EK must be refused: its private key can be computed.
func HasROCAFingerprint(pub *rsa.PublicKey) bool {
	if pub == nil || pub.N == nil {
		return false
	}
	r := new(big.Int)
	for i, q := range rocaPrimes {
		r.Mod(pub.N, big.NewInt(q))
		if !rocaSubgroups[i][r.Int64()] {
			return false
		}
	}
	return true
}
