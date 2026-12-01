// Package protocol defines the JSON messages between shard-node and a verifier, and the
// domain-separated data a TPM quote must cover.
package protocol

import (
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"errors"
)

// Labels keep enrollment and epoch quotes from ever being confused with each other.
const (
	EpochLabel = "SHRD-epoch v1"
	NodeIDLen  = 8 // bytes; shown as 16 hex characters
)

// NodeID is the first 8 bytes of SHAKE256(identity public key), as hex. It is derived from the
// post-quantum identity key, never from the TPM.
func NodeID(identityPK []byte) string {
	h := sha3.NewSHAKE256()
	h.Write(identityPK)
	out := make([]byte, NodeIDLen)
	h.Read(out)
	return hex.EncodeToString(out)
}

// EpochBinding is the qualifyingData for an epoch quote:
// SHAKE256("SHRD-epoch v1" ‖ u64be(epoch) ‖ nonce ‖ identityPK, 32 bytes).
func EpochBinding(epoch uint64, nonce, identityPK []byte) ([]byte, error) {
	if len(nonce) != 32 || len(identityPK) != 32 {
		return nil, errors.New("protocol: nonce and identity key must be 32 bytes")
	}
	h := sha3.NewSHAKE256()
	h.Write([]byte(EpochLabel))
	var e [8]byte
	binary.BigEndian.PutUint64(e[:], epoch)
	h.Write(e[:])
	h.Write(nonce)
	h.Write(identityPK)
	out := make([]byte, 32)
	h.Read(out)
	return out, nil
}

// AKParams carries attest.AttestationParameters over the wire.
type AKParams struct {
	Public                  []byte `json:"public"`
	UseTCSDActivationFormat bool   `json:"use_tcsd_activation_format,omitempty"`
	CreateData              []byte `json:"create_data"`
	CreateAttestation       []byte `json:"create_attestation"`
	CreateSignature         []byte `json:"create_signature"`
}

// TPMInfo is what the node reports about its TPM. The verifier treats it as a hint: only the
// EK certificate chain is authoritative.
type TPMInfo struct {
	VendorID string   `json:"vendor_id"`
	Firmware string   `json:"firmware"`
	OSNotes  []string `json:"os_notes,omitempty"`
}

// PCR is one PCR value included with a quote.
type PCR struct {
	Index  int    `json:"index"`
	Digest []byte `json:"digest"`
}

// Quote is a TPM2_Quote result.
type Quote struct {
	Quote     []byte `json:"quote"`
	Signature []byte `json:"signature"`
	PCRs      []PCR  `json:"pcrs"` // SHA-256 bank
}

// EnrollStart is the node's first enrollment message.
type EnrollStart struct {
	Operator string   `json:"operator"` // EVM address that will own the stake
	Name     string   `json:"name,omitempty"`
	EKCert   []byte   `json:"ek_cert,omitempty"` // DER, if the OS or vendor provided one
	EKPublic []byte   `json:"ek_public"`         // PKIX
	AK       AKParams `json:"ak"`
	TPM      TPMInfo  `json:"tpm"`
}

// EnrollChallenge is the verifier's reply: a credential only this TPM can activate, and the
// nonce the identity quote must bind.
type EnrollChallenge struct {
	Session    string `json:"session"`
	Credential []byte `json:"credential"`
	Secret     []byte `json:"secret"`
	Nonce      []byte `json:"nonce"`
}

// EnrollFinish completes enrollment.
type EnrollFinish struct {
	Session          string `json:"session"`
	ActivationSecret []byte `json:"activation_secret"`
	IdentityPK       []byte `json:"identity_pk"`
	Quote            Quote  `json:"quote"`
	PossessionSig    []byte `json:"possession_sig"`
}

// EnrollResult is the verifier's final answer.
type EnrollResult struct {
	NodeID   string   `json:"node_id"`
	Epoch    uint64   `json:"epoch"`
	Warnings []string `json:"warnings,omitempty"`
}

// Epoch is the current epoch challenge.
type Epoch struct {
	Epoch        uint64 `json:"epoch"`
	Nonce        []byte `json:"nonce"`
	EpochSeconds int    `json:"epoch_seconds"`
	EndsAt       string `json:"ends_at"`
}

// EpochQuote answers one epoch challenge.
type EpochQuote struct {
	Epoch uint64 `json:"epoch"`
	Quote Quote  `json:"quote"`
}

// Error is the body of every non-2xx response.
type Error struct {
	Error string `json:"error"`
}
