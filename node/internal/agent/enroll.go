package agent

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/google/go-attestation/attest"

	"shard/node/internal/host"
	"shard/node/internal/identity"
	"shard/node/internal/protocol"
)

// EnrollOptions are the inputs to Enroll.
type EnrollOptions struct {
	Verifier  string
	Operator  string
	Name      string
	StatePath string
	Logf      func(string, ...any)
}

func vendorASCII(id attest.TCGVendorID) string {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(id))
	return strings.TrimSpace(strings.TrimRight(string(b), "\x00"))
}

func pcrsFrom(list []attest.PCR) []protocol.PCR {
	out := make([]protocol.PCR, len(list))
	for i, p := range list {
		out[i] = protocol.PCR{Index: p.Index, Digest: p.Digest}
	}
	return out
}

// Enroll runs the full enrollment protocol and saves the node state. It needs administrator
// rights on Windows, where only administrators may use the TPM's endorsement key.
func Enroll(o EnrollOptions) (*State, error) {
	logf := o.Logf
	if runtime.GOOS == "windows" && !host.Collect().Elevated {
		return nil, errors.New("enrollment needs administrator rights on Windows: run it from an elevated PowerShell")
	}
	c := NewClient(o.Verifier)

	tpm, err := attest.OpenTPM(nil)
	if err != nil {
		return nil, fmt.Errorf("opening the TPM: %w", err)
	}
	defer tpm.Close()
	info, err := tpm.Info()
	if err != nil {
		return nil, err
	}
	eks, err := tpm.EKs()
	if err != nil {
		return nil, fmt.Errorf("reading the endorsement key: %w", err)
	}
	var ek *attest.EK
	for i := range eks {
		if _, ok := eks[i].Public.(*rsa.PublicKey); ok {
			ek = &eks[i]
			break
		}
	}
	if ek == nil {
		return nil, errors.New("no RSA endorsement key found")
	}
	ekPub := ek.Public
	if osEK, err := host.TPMEKPublic(); err == nil && osEK != nil {
		ekPub = osEK
	}
	ekDER, err := x509.MarshalPKIXPublicKey(ekPub)
	if err != nil {
		return nil, err
	}
	var certDER []byte
	if ek.Certificate != nil {
		certDER = ek.Certificate.Raw
	}

	akName := "shard-node-" + hex.EncodeToString(randBytes(6))
	ak, err := tpm.NewAK(&attest.AKConfig{Name: akName, Algorithm: attest.RSA}) // RSA: immune to TPM-FAIL
	if err != nil {
		return nil, fmt.Errorf("creating the attestation key: %w", err)
	}
	keep := false
	defer func() {
		ak.Close(tpm)
		if !keep {
			_ = host.DeleteAK(akName)
		}
	}()
	params := ak.AttestationParameters()

	logf("asking the verifier for a challenge")
	var ch protocol.EnrollChallenge
	err = c.Post("/v1/enroll/start", protocol.EnrollStart{
		Operator: o.Operator, Name: o.Name, EKCert: certDER, EKPublic: ekDER,
		AK: protocol.AKParams{Public: params.Public, UseTCSDActivationFormat: params.UseTCSDActivationFormat,
			CreateData: params.CreateData, CreateAttestation: params.CreateAttestation, CreateSignature: params.CreateSignature},
		TPM: protocol.TPMInfo{VendorID: vendorASCII(info.Manufacturer),
			Firmware: fmt.Sprintf("%d.%d", info.FirmwareVersionMajor, info.FirmwareVersionMinor), OSNotes: host.Collect().TPMNotes},
	}, &ch)
	if err != nil {
		return nil, err
	}

	logf("activating the credential in the TPM")
	secret, err := ak.ActivateCredentialWithEK(tpm, attest.EncryptedCredential{Credential: ch.Credential, Secret: ch.Secret}, *ek)
	if err != nil {
		return nil, fmt.Errorf("credential activation: %w", err)
	}

	logf("creating the post-quantum identity key")
	seed := randBytes(identity.SeedLen)
	defer clear(seed)
	pub, priv, err := identity.Derive(seed, "node", 0)
	if err != nil {
		return nil, err
	}
	pk, _ := identity.PublicBytes(pub)
	binding, err := identity.BindingData(ch.Nonce, pk)
	if err != nil {
		return nil, err
	}
	q, err := ak.Quote(tpm, binding, attest.HashSHA256)
	if err != nil {
		return nil, fmt.Errorf("TPM quote: %w", err)
	}
	pcrs, err := tpm.PCRs(attest.HashSHA256)
	if err != nil {
		return nil, err
	}
	logf("signing the proof of possession (SLH-DSA, takes a second or two)")
	sig, err := identity.ProvePossession(&priv, rand.Reader, ch.Nonce)
	if err != nil {
		return nil, err
	}

	var res protocol.EnrollResult
	err = c.Post("/v1/enroll/finish", protocol.EnrollFinish{Session: ch.Session, ActivationSecret: secret, IdentityPK: pk,
		Quote: protocol.Quote{Quote: q.Quote, Signature: q.Signature, PCRs: pcrsFrom(pcrs)}, PossessionSig: sig}, &res)
	if err != nil {
		return nil, err
	}
	for _, w := range res.Warnings {
		logf("warning: %s", w)
	}

	blob, err := ak.Marshal()
	if err != nil {
		return nil, err
	}
	protected, err := protectSeed(seed)
	if err != nil {
		return nil, fmt.Errorf("protecting the identity seed: %w", err)
	}
	st := &State{Verifier: c.Base, NodeID: res.NodeID, Operator: o.Operator, Name: o.Name, AKName: akName, AKBlob: blob,
		ProtectedSeed: protected, SeedProtect: seedProtection, IdentityPK: pk, EnrolledAt: time.Now().UTC()}
	if err := st.Save(o.StatePath); err != nil {
		return nil, err
	}
	keep = true
	return st, nil
}

func randBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}
