// Package jam implements SHARD's private transfers ("Jam"): a shielded pool of encrypted notes,
// epoch-batched fixed-amount deposits and withdrawals, shuffled release of each epoch's
// transactions, post-quantum note encryption and viewing keys (docs/private-transfers.md).
//
// DEVNET STAND-IN: a real spend proves, in zero knowledge (Stwo), that the spender knows a note
// in the tree and its nullifier key. That circuit is not written yet, so on the devnet a spend
// REVEALS its witness to the verifier. Devnet Jam transfers are NOT private from the verifier.
// Everything else here (keys, encryption, tree, nullifiers, batching, scanning) is the real design.
package jam

import (
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha3"
	"encoding/hex"
	"errors"

	"shard/node/internal/kmac"
)

const keyLabel = "SHRD-jam v1"

// SpendingKey is the 32-byte root secret of a Jam account. Whoever holds it can spend.
type SpendingKey [32]byte

// NewSpendingKey returns a fresh random spending key.
func NewSpendingKey() (SpendingKey, error) {
	var sk SpendingKey
	_, err := rand.Read(sk[:])
	return sk, err
}

func (sk SpendingKey) derive(purpose string, n int) []byte {
	return kmac.Sum256(sk[:], []byte(purpose), n, []byte(keyLabel))
}

// NullifierKey proves ownership inside a spend and derives nullifiers. It never leaves the
// wallet (except in the devnet stand-in, see the package comment).
func (sk SpendingKey) NullifierKey() [32]byte {
	var nk [32]byte
	copy(nk[:], sk.derive("nk", 32))
	return nk
}

// ViewingKey lets its holder find and read the notes sent to an address, but not spend them.
type ViewingKey struct {
	mlkem  *mlkem.DecapsulationKey768
	x25519 *ecdh.PrivateKey
	owner  [32]byte
}

// ViewingKey derives the incoming viewing key.
func (sk SpendingKey) ViewingKey() (*ViewingKey, error) {
	dk, err := mlkem.NewDecapsulationKey768(sk.derive("ivk-mlkem", 64))
	if err != nil {
		return nil, err
	}
	xk, err := ecdh.X25519().NewPrivateKey(sk.derive("ivk-x25519", 32))
	if err != nil {
		return nil, err
	}
	return &ViewingKey{mlkem: dk, x25519: xk, owner: OwnerTag(sk.NullifierKey())}, nil
}

// OwnerTag = SHAKE256("SHRD-jam-owner v1" ‖ nk). It is public (part of the address) and binds
// notes to the nullifier key without revealing it.
func OwnerTag(nk [32]byte) [32]byte { return hash32("SHRD-jam-owner v1", nk[:]) }

// Address is what a sender needs: where to encrypt the note and whose owner tag to put in it.
type Address struct {
	MLKEM  []byte   `json:"mlkem"`  // ML-KEM-768 encapsulation key, 1184 bytes
	X25519 []byte   `json:"x25519"` // 32 bytes
	Owner  [32]byte `json:"owner"`
}

// Address returns the public address for this viewing key.
func (vk *ViewingKey) Address() Address {
	return Address{MLKEM: vk.mlkem.EncapsulationKey().Bytes(), X25519: vk.x25519.PublicKey().Bytes(), Owner: vk.owner}
}

// Export serialises the viewing key (seed form) for handing to an auditor.
func (vk *ViewingKey) Export() string {
	return hex.EncodeToString(append(append(vk.mlkem.Bytes(), vk.x25519.Bytes()...), vk.owner[:]...))
}

// ImportViewingKey parses Export output.
func ImportViewingKey(s string) (*ViewingKey, error) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 64+32+32 {
		return nil, errors.New("jam: viewing key must be 128 bytes of hex")
	}
	dk, err := mlkem.NewDecapsulationKey768(b[:64])
	if err != nil {
		return nil, err
	}
	xk, err := ecdh.X25519().NewPrivateKey(b[64:96])
	if err != nil {
		return nil, err
	}
	var owner [32]byte
	copy(owner[:], b[96:])
	return &ViewingKey{mlkem: dk, x25519: xk, owner: owner}, nil
}

func hash32(label string, parts ...[]byte) [32]byte {
	h := sha3.NewSHAKE256()
	h.Write([]byte(label))
	for _, p := range parts {
		h.Write(p)
	}
	var out [32]byte
	h.Read(out[:])
	return out
}
