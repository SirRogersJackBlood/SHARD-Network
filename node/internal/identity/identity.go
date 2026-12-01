// Package identity implements the SHARD node identity from docs/identity-keys.md:
// an SLH-DSA-SHAKE-128s key derived with KMAC256, bound to a TPM by quoting a hash of it.
package identity

import (
	"bytes"
	"crypto/sha3"
	"encoding/binary"
	"errors"
	"io"

	"github.com/cloudflare/circl/sign/slhdsa"

	"shard/node/internal/kmac"
)

const (
	// DeriveLabel is the KMAC customization string for SHARD key derivation.
	DeriveLabel = "SHRD-key v1"
	// BindLabel domain-separates the TPM quote's qualifyingData.
	BindLabel = "SHRD-bind v1"
	// PossessionContext is the FIPS 205 context string for the proof-of-possession signature.
	PossessionContext = "SHRD-enroll v1"

	// Scheme is the node identity parameter set.
	Scheme = slhdsa.SHAKE_128s
	// SeedLen is the master seed length in bytes.
	SeedLen = 32
	// NonceLen is the verifier nonce length in bytes.
	NonceLen = 32
	// okmLen is SK.seed ‖ SK.prf ‖ PK.seed, 3 × n with n = 16 for SLH-DSA-SHAKE-128s.
	okmLen = 48
)

// SeedMaterial returns KMAC256(seed, u32be(len(account)) ‖ account ‖ u64be(index), 384, "SHRD-key v1").
func SeedMaterial(seed []byte, account string, index uint64) ([]byte, error) {
	if len(seed) != SeedLen {
		return nil, errors.New("identity: seed must be 32 bytes")
	}
	x := make([]byte, 0, 4+len(account)+8)
	x = binary.BigEndian.AppendUint32(x, uint32(len(account)))
	x = append(x, account...)
	x = binary.BigEndian.AppendUint64(x, index)
	return kmac.Sum256(seed, x, okmLen, []byte(DeriveLabel)), nil
}

// Derive returns the SLH-DSA-SHAKE-128s key pair for (seed, account, index).
// The KMAC output feeds FIPS 205 key generation as SK.seed, SK.prf, PK.seed in that order.
func Derive(seed []byte, account string, index uint64) (slhdsa.PublicKey, slhdsa.PrivateKey, error) {
	okm, err := SeedMaterial(seed, account, index)
	if err != nil {
		return slhdsa.PublicKey{}, slhdsa.PrivateKey{}, err
	}
	r := bytes.NewReader(okm)
	pub, priv, err := slhdsa.GenerateKey(r, Scheme)
	if err == nil && r.Len() != 0 {
		err = errors.New("identity: key generation did not consume exactly 48 bytes")
	}
	return pub, priv, err
}

// PublicBytes returns the 32-byte encoding of an identity public key (PK.seed ‖ PK.root).
func PublicBytes(pub slhdsa.PublicKey) ([]byte, error) {
	return pub.MarshalBinary()
}

// ParsePublic decodes a 32-byte SLH-DSA-SHAKE-128s public key.
func ParsePublic(b []byte) (slhdsa.PublicKey, error) {
	pub := slhdsa.PublicKey{ID: Scheme}
	if len(b) != 32 {
		return pub, errors.New("identity: public key must be 32 bytes")
	}
	return pub, pub.UnmarshalBinary(b)
}

// BindingData returns SHAKE256("SHRD-bind v1" ‖ verifierNonce ‖ identityPK, 32 bytes).
// It is passed to the TPM as the quote's qualifyingData.
func BindingData(verifierNonce, identityPK []byte) ([]byte, error) {
	if len(verifierNonce) != NonceLen {
		return nil, errors.New("identity: verifier nonce must be 32 bytes")
	}
	if len(identityPK) != 32 {
		return nil, errors.New("identity: public key must be 32 bytes")
	}
	h := sha3.NewSHAKE256()
	h.Write([]byte(BindLabel))
	h.Write(verifierNonce)
	h.Write(identityPK)
	out := make([]byte, 32)
	h.Read(out)
	return out, nil
}

// ProvePossession signs the verifier nonce, so a node cannot register someone else's
// public key under its own TPM.
func ProvePossession(priv *slhdsa.PrivateKey, rand io.Reader, verifierNonce []byte) ([]byte, error) {
	return slhdsa.SignRandomized(priv, rand, slhdsa.NewMessage(verifierNonce), []byte(PossessionContext))
}

// CheckPossession verifies a ProvePossession signature.
func CheckPossession(pub *slhdsa.PublicKey, verifierNonce, sig []byte) bool {
	return slhdsa.Verify(pub, slhdsa.NewMessage(verifierNonce), sig, []byte(PossessionContext))
}
