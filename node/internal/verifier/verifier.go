// Package verifier is the network side of SHARD enrollment (docs/node-hardware.md).
//
// It never talks to a TPM. Everything it decides is based on data a node sends it, so the
// same code can later run behind a network API unchanged.
package verifier

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/asn1"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/google/go-attestation/attest"
)

// Allowlist is the governed list of TPM vendors (allowlist.json).
type Allowlist struct {
	Version  int      `json:"version"`
	Vendors  []Vendor `json:"vendors"`
	Excluded []Vendor `json:"excluded"`
}

// Vendor is one TCG vendor entry.
type Vendor struct {
	Name        string `json:"name"`
	TCGVendorID string `json:"tcg_vendor_id"`
	Kind        string `json:"kind"` // "firmware", "discrete", "virtual", "software"
	Note        string `json:"note,omitempty"`
}

// Verifier holds the allowlist, the trusted vendor roots and the one-node-per-EK registry.
type Verifier struct {
	Allow         Allowlist
	roots         *x509.CertPool
	intermediates *x509.CertPool
	RootNames     []string
	rootVendor    map[[32]byte]string // SHA-256 of a root certificate -> TCG vendor ID (its folder)

	mu       sync.Mutex
	registry map[[32]byte]string // EK fingerprint -> identity key (hex)
}

// Load reads allowlist.json and every certificate in rootsDir. Self-signed certificates
// become roots; everything else becomes an intermediate. A root's vendor is the name of the
// top-level folder it sits in (roots/INTC/..., roots/AMD/...), so the vendor of a TPM can be
// read from its EK chain instead of from what the TPM reports.
func Load(allowlistPath, rootsDir string) (*Verifier, error) {
	raw, err := os.ReadFile(allowlistPath)
	if err != nil {
		return nil, err
	}
	v := &Verifier{roots: x509.NewCertPool(), intermediates: x509.NewCertPool(), registry: map[[32]byte]string{},
		rootVendor: map[[32]byte]string{}}
	if err := json.Unmarshal(raw, &v.Allow); err != nil {
		return nil, fmt.Errorf("allowlist: %w", err)
	}
	err = filepath.WalkDir(rootsDir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if e.IsDir() || !slices.Contains([]string{".pem", ".crt", ".cer", ".der"}, ext) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, c := range parseCerts(data) {
			if isSelfSigned(c) {
				v.roots.AddCert(c)
				v.RootNames = append(v.RootNames, c.Subject.String())
				if rel, err := filepath.Rel(rootsDir, path); err == nil {
					if parts := strings.Split(filepath.ToSlash(rel), "/"); len(parts) > 1 {
						v.rootVendor[sha256.Sum256(c.Raw)] = strings.ToUpper(parts[0])
					}
				}
			} else {
				v.intermediates.AddCert(c)
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return v, nil
}

func parseCerts(data []byte) []*x509.Certificate {
	var out []*x509.Certificate
	rest := data
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			break
		}
		if c, err := x509.ParseCertificate(b.Bytes); err == nil {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		if c, err := x509.ParseCertificate(data); err == nil {
			out = append(out, c)
		}
	}
	return out
}

func isSelfSigned(c *x509.Certificate) bool {
	return c.CheckSignatureFrom(c) == nil
}

// NewNonce returns 32 fresh random bytes.
func NewNonce() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

// VendorCheck reports what the TPM's self-reported vendor ID says. The vendor ID is a hint
// only: it is reported by the TPM itself, so only the EK certificate chain is authoritative.
type VendorCheck struct {
	VendorID string `json:"vendor_id"`
	Name     string `json:"name,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Listed   bool   `json:"listed"`
	Excluded bool   `json:"excluded"`
}

func (v *Verifier) CheckVendor(id string) VendorCheck {
	id = strings.TrimSpace(strings.TrimRight(id, "\x00"))
	out := VendorCheck{VendorID: id}
	for _, x := range v.Allow.Vendors {
		if strings.EqualFold(x.TCGVendorID, id) {
			out.Listed, out.Name, out.Kind = true, x.Name, x.Kind
		}
	}
	for _, x := range v.Allow.Excluded {
		if strings.EqualFold(x.TCGVendorID, id) {
			out.Excluded, out.Name, out.Kind = true, x.Name, x.Kind
		}
	}
	return out
}

// EKCheck is the result of checking an EK certificate against the vendor roots.
type EKCheck struct {
	HasCertificate bool     `json:"has_certificate"`
	Issuer         string   `json:"issuer,omitempty"`
	IssuerURLs     []string `json:"issuer_cert_urls,omitempty"`
	ChainVerified  bool     `json:"chain_verified"`
	ChainTo        string   `json:"chain_to,omitempty"`
	// Vendor is the TCG vendor ID of the root the chain ends at: authenticated, unlike the
	// vendor ID the TPM reports about itself.
	Vendor      string   `json:"vendor,omitempty"`
	WeakKeyROCA bool     `json:"weak_key_roca"`
	KeyMatches  bool     `json:"key_matches_tpm_ek"`
	Problems    []string `json:"problems,omitempty"`
}

// TCG OIDs that appear as critical extensions in EK certificates and that Go's x509
// package does not process itself.
var (
	oidSubjectAltName       = asn1.ObjectIdentifier{2, 5, 29, 17}
	oidSubjectDirectoryAttr = asn1.ObjectIdentifier{2, 5, 29, 9}
)

// CheckEKCertificate verifies that cert chains to an allowlisted root and that it
// certifies tpmEK, the EK public key the TPM actually used in credential activation.
func (v *Verifier) CheckEKCertificate(cert *x509.Certificate, tpmEK crypto.PublicKey) EKCheck {
	out := EKCheck{HasCertificate: cert != nil}
	if cert == nil {
		out.Problems = append(out.Problems, "no EK certificate available")
		return out
	}
	out.Issuer = cert.Issuer.String()
	out.IssuerURLs = cert.IssuingCertificateURL
	out.KeyMatches = samePublicKey(cert.PublicKey, tpmEK)
	if rk, ok := tpmEK.(*rsa.PublicKey); ok && HasROCAFingerprint(rk) {
		out.WeakKeyROCA = true
		out.Problems = append(out.Problems, "EK has the ROCA fingerprint (CVE-2017-15361): its private key can be recovered")
	}
	if !out.KeyMatches {
		out.Problems = append(out.Problems, "EK certificate does not certify the TPM's EK")
	}

	// EK certificates commonly mark the TPM-attribute SAN critical; accept the TCG ones.
	c := *cert
	c.UnhandledCriticalExtensions = slices.DeleteFunc(slices.Clone(c.UnhandledCriticalExtensions),
		func(o asn1.ObjectIdentifier) bool {
			return o.Equal(oidSubjectAltName) || o.Equal(oidSubjectDirectoryAttr)
		})
	if len(v.RootNames) == 0 {
		out.Problems = append(out.Problems, "no vendor roots loaded (add them to roots/)")
		return out
	}
	chains, err := c.Verify(x509.VerifyOptions{
		Roots:         v.roots,
		Intermediates: v.intermediates,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	if err != nil {
		out.Problems = append(out.Problems, "chain: "+err.Error())
		return out
	}
	out.ChainVerified = true
	chain := chains[0]
	out.ChainTo = chain[len(chain)-1].Subject.String()
	vendors := map[string]bool{}
	for _, ch := range chains {
		vendors[v.rootVendor[sha256.Sum256(ch[len(ch)-1].Raw)]] = true
	}
	if len(vendors) == 1 {
		for id := range vendors {
			out.Vendor = id
		}
	} else {
		out.Problems = append(out.Problems, "EK certificate chains to roots of more than one vendor")
	}
	return out
}

func samePublicKey(a, b crypto.PublicKey) bool {
	type equaler interface{ Equal(crypto.PublicKey) bool }
	if e, ok := a.(equaler); ok {
		return e.Equal(b)
	}
	return false
}

// Challenge checks the AK's creation data and returns a credential that only the TPM
// holding both ek and this AK can decrypt (TPM2_MakeCredential).
func Challenge(ek crypto.PublicKey, ak attest.AttestationParameters) ([]byte, *attest.EncryptedCredential, error) {
	p := attest.ActivationParameters{EK: ek, AK: ak}
	if err := p.CheckAKParameters(); err != nil {
		return nil, nil, fmt.Errorf("AK parameters: %w", err)
	}
	return p.Generate()
}

// CheckActivation compares the secret the node recovered with the one the verifier sent.
func CheckActivation(want, got []byte) bool {
	return len(want) > 0 && subtle.ConstantTimeCompare(want, got) == 1
}

// CheckQuote verifies an AK-signed quote over pcrs whose qualifyingData is bindingData.
func CheckQuote(akPublic []byte, q attest.Quote, pcrs []attest.PCR, bindingData []byte) error {
	pub, err := attest.ParseAKPublic(akPublic)
	if err != nil {
		return fmt.Errorf("AK public: %w", err)
	}
	return pub.Verify(q, pcrs, bindingData)
}

// EKFingerprint is SHA-256 over the PKIX encoding of the EK public key.
func EKFingerprint(ek crypto.PublicKey) ([32]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(ek)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(der), nil
}

// Register records one identity per EK. It fails if the EK already registered a
// different identity.
func (v *Verifier) Register(ek crypto.PublicKey, identityHex string) error {
	fp, err := EKFingerprint(ek)
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if prev, ok := v.registry[fp]; ok && prev != identityHex {
		return errors.New("this EK already registered a different node identity")
	}
	v.registry[fp] = identityHex
	return nil
}
