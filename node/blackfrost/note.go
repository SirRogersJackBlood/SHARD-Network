package blackfrost

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/rand"
	"encoding/json"
	"errors"
)

// Note is a private coin: a value owned by whoever knows the nullifier key behind Owner.
// Owner, Rho and R are canonical digests (8 field elements each, see poseidon2.go).
type Note struct {
	Value uint64   `json:"value"` // base units of SHRD, below MaxNoteValue
	Owner [32]byte `json:"owner"`
	Rho   [32]byte `json:"rho"` // uniqueness
	R     [32]byte `json:"r"`   // commitment randomness (hiding)
}

// NewNote creates a note for an owner with fresh randomness.
func NewNote(value uint64, owner [32]byte) (Note, error) {
	n := Note{Value: value, Owner: owner}
	if err := n.Valid(); err != nil {
		return n, err
	}
	var err error
	if n.Rho, err = randomDigest(); err != nil {
		return n, err
	}
	n.R, err = randomDigest()
	return n, err
}

// Valid checks that the note can be committed and proven: value in range, fields canonical.
func (n Note) Valid() error {
	if n.Value >= MaxNoteValue {
		return errors.New("blackfrost: note value out of range")
	}
	if !Canonical(n.Owner) || !Canonical(n.Rho) || !Canonical(n.R) {
		return ErrNotCanonical
	}
	return nil
}

// Commitment is the note's public commitment (Poseidon2 sponge, see poseidon2.go).
func (n Note) Commitment() [32]byte { return noteCommitment(n.Value, n.Owner, n.Rho, n.R) }

// Ciphertext is an encrypted note, published with its commitment.
type Ciphertext struct {
	KEM []byte `json:"kem"` // ML-KEM-768 ciphertext, 1088 bytes
	Eph []byte `json:"eph"` // ephemeral X25519 public key, 32 bytes
	Box []byte `json:"box"` // AES-256-GCM(note)
}

// sharedKey combines both KEMs so the note stays secret if either one holds (X-Wing style):
// SHAKE256("SHRD-blackfrost-kem v1" ‖ ss_mlkem ‖ ss_x25519 ‖ kem_ct ‖ eph_pub ‖ recipient_x25519).
func sharedKey(ssML, ssX, kemCT, eph, recipientX []byte) []byte {
	k := hash32("SHRD-blackfrost-kem v1", ssML, ssX, kemCT, eph, recipientX)
	return k[:]
}

func seal(key, plaintext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// The key is fresh for every note (new KEM encapsulation), so a fixed nonce is safe.
	return g.Seal(nil, make([]byte, g.NonceSize()), plaintext, aad), nil
}

func open(key, box, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return g.Open(nil, make([]byte, g.NonceSize()), box, aad)
}

// Encrypt encrypts a note to an address. The commitment is bound as associated data, so a
// ciphertext cannot be moved onto another note.
func Encrypt(n Note, to Address) (Ciphertext, error) {
	ek, err := mlkem.NewEncapsulationKey768(to.MLKEM)
	if err != nil {
		return Ciphertext{}, err
	}
	rx, err := ecdh.X25519().NewPublicKey(to.X25519)
	if err != nil {
		return Ciphertext{}, err
	}
	ssML, kemCT := ek.Encapsulate()
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return Ciphertext{}, err
	}
	ssX, err := eph.ECDH(rx)
	if err != nil {
		return Ciphertext{}, err
	}
	body, _ := json.Marshal(n)
	cm := n.Commitment()
	box, err := seal(sharedKey(ssML, ssX, kemCT, eph.PublicKey().Bytes(), to.X25519), body, cm[:])
	return Ciphertext{KEM: kemCT, Eph: eph.PublicKey().Bytes(), Box: box}, err
}

// ErrNotMine means the ciphertext is not addressed to this viewing key (or was tampered with).
var ErrNotMine = errors.New("blackfrost: note not addressed to this key")

// Decrypt tries to open a ciphertext published with commitment cm.
func (vk *ViewingKey) Decrypt(c Ciphertext, cm [32]byte) (Note, error) {
	ssML, err := vk.mlkem.Decapsulate(c.KEM)
	if err != nil {
		return Note{}, ErrNotMine
	}
	eph, err := ecdh.X25519().NewPublicKey(c.Eph)
	if err != nil {
		return Note{}, ErrNotMine
	}
	ssX, err := vk.x25519.ECDH(eph)
	if err != nil {
		return Note{}, ErrNotMine
	}
	body, err := open(sharedKey(ssML, ssX, c.KEM, c.Eph, vk.x25519.PublicKey().Bytes()), c.Box, cm[:])
	if err != nil {
		return Note{}, ErrNotMine
	}
	var n Note
	if err := json.Unmarshal(body, &n); err != nil || n.Valid() != nil || n.Commitment() != cm || n.Owner != vk.owner {
		return Note{}, ErrNotMine
	}
	return n, nil
}
