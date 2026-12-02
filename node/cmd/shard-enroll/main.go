// Command shard-enroll runs the SHARD node enrollment flow (docs/node-hardware.md) on this
// machine's TPM, with the node and the verifier in one process, and writes a JSON report.
//
// It changes nothing permanent: the attestation key it creates is deleted on exit, and the
// node identity seed is random and kept only in memory.
package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/google/go-attestation/attest"
	"github.com/google/go-tpm/legacy/tpm2"

	"shard/node/internal/host"
	"shard/node/internal/identity"
	"shard/node/internal/verifier"
)

// toolVersion is set at release time with -ldflags "-X main.toolVersion=...".
var toolVersion = "dev"

// Report is the JSON written by the tool. It is designed to be shared: it contains no EK
// public key, EK serial number or other stable chip identifier unless -include-ek-fingerprint
// is given.
type Report struct {
	Tool     string    `json:"tool"`
	Version  string    `json:"version"`
	Time     time.Time `json:"time"`
	Host     host.Info `json:"host"`
	TPM      TPMInfo   `json:"tpm"`
	EK       EKInfo    `json:"ek"`
	AK       StepInfo  `json:"ak"`
	Activate StepInfo  `json:"credential_activation"`
	Identity IdentInfo `json:"identity"`
	Quote    QuoteInfo `json:"quote"`
	Register StepInfo  `json:"registration"`
	Verdict  Verdict   `json:"verdict"`
}

type TPMInfo struct {
	VendorID        string               `json:"vendor_id"`
	VendorName      string               `json:"vendor_name"`
	VendorInfo      string               `json:"vendor_info"`
	FirmwareVersion string               `json:"firmware_version"`
	Allowlist       verifier.VendorCheck `json:"allowlist"`
	PCRBanks        []string             `json:"pcr_banks"`
}

type EKInfo struct {
	Count          int              `json:"count"`
	Algorithm      string           `json:"algorithm"`
	Source         string           `json:"public_key_source"`
	CertSource     string           `json:"cert_source"` // "os/nv", "vendor-service", "none"
	CertificateURL string           `json:"certificate_url_host,omitempty"`
	Check          verifier.EKCheck `json:"check"`
	Fingerprint    string           `json:"fingerprint_sha256,omitempty"`
}

type StepInfo struct {
	Path      string   `json:"path,omitempty"`
	Notes     []string `json:"notes,omitempty"`
	OK        bool     `json:"ok"`
	Algorithm string   `json:"algorithm,omitempty"`
	Millis    float64  `json:"ms"`
	Error     string   `json:"error,omitempty"`
}

type IdentInfo struct {
	Scheme        string  `json:"scheme"`
	PublicKey     string  `json:"public_key_hex"`
	KeygenMillis  float64 `json:"keygen_ms"`
	SignMillis    float64 `json:"possession_sign_ms"`
	SignatureSize int     `json:"signature_bytes"`
	VerifyMillis  float64 `json:"possession_verify_ms"`
	PossessionOK  bool    `json:"possession_ok"`
	Error         string  `json:"error,omitempty"`
}

type QuoteInfo struct {
	OK     bool              `json:"ok"`
	Millis float64           `json:"ms"`
	Error  string            `json:"error,omitempty"`
	PCRs   map[string]string `json:"pcrs_sha256,omitempty"`
}

type Verdict struct {
	WouldEnroll bool     `json:"would_enroll"`
	Reasons     []string `json:"reasons"`
	Warnings    []string `json:"warnings,omitempty"`
}

func main() {
	out := flag.String("out", "enroll-report.json", "where to write the JSON report")
	allowPath := flag.String("allowlist", "allowlist.json", "vendor allowlist")
	rootsDir := flag.String("roots", "roots", "directory of trusted vendor root and intermediate certificates")
	fetch := flag.Bool("fetch-ek-cert", false, "if the OS has no EK certificate, fetch it from the vendor's EK service (sends a hash of the EK to Intel or AMD)")
	withFP := flag.Bool("include-ek-fingerprint", false, "include the EK fingerprint in the report (a stable identifier for this chip)")
	pcrs := flag.Bool("pcrs", false, "include SHA-256 PCR values 0-23 in the report")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("shard-enroll", toolVersion)
		return
	}

	r := run(*allowPath, *rootsDir, *fetch, *withFP, *pcrs)
	b, _ := json.MarshalIndent(r, "", "  ")
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write report:", err)
		os.Exit(2)
	}
	printSummary(r, *out)
	if !r.Verdict.WouldEnroll {
		os.Exit(1)
	}
}

func ms(start time.Time) float64 { return float64(time.Since(start).Microseconds()) / 1000 }

func vendorASCII(id attest.TCGVendorID) string {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(id))
	return strings.TrimSpace(strings.TrimRight(string(b), "\x00"))
}

func run(allowPath, rootsDir string, fetch, withFP, wantPCRs bool) *Report {
	r := &Report{Tool: "shard-enroll", Version: toolVersion, Time: time.Now().UTC().Truncate(time.Second), Host: host.Collect()}
	fail := func(reason string) *Report {
		r.Verdict.Reasons = append(r.Verdict.Reasons, reason)
		return r
	}

	v, err := verifier.Load(allowPath, rootsDir)
	if err != nil {
		return fail("verifier setup: " + err.Error())
	}

	tpm, err := attest.OpenTPM(nil)
	if err != nil {
		return fail("open TPM: " + err.Error())
	}
	defer tpm.Close()

	// --- TPM facts ----------------------------------------------------------------------
	if info, err := tpm.Info(); err == nil {
		r.TPM.VendorID = vendorASCII(info.Manufacturer)
		r.TPM.VendorName = info.Manufacturer.String()
		r.TPM.VendorInfo = strings.TrimSpace(strings.TrimRight(info.VendorInfo, "\x00"))
		r.TPM.FirmwareVersion = fmt.Sprintf("%d.%d", info.FirmwareVersionMajor, info.FirmwareVersionMinor)
		r.TPM.Allowlist = v.CheckVendor(r.TPM.VendorID)
	} else {
		return fail("TPM info: " + err.Error())
	}
	if banks, err := tpm.PCRBanks(); err == nil {
		for _, b := range banks {
			r.TPM.PCRBanks = append(r.TPM.PCRBanks, b.String())
		}
	}

	// --- Endorsement key ----------------------------------------------------------------
	eks, err := tpm.EKs()
	if err != nil {
		return fail("read EK: " + err.Error())
	}
	r.EK.Count = len(eks)
	var ek *attest.EK
	for i := range eks { // Credential activation on Windows uses the RSA EK.
		if _, ok := eks[i].Public.(*rsa.PublicKey); ok {
			ek = &eks[i]
			break
		}
	}
	if ek == nil {
		return fail("no RSA endorsement key found")
	}
	r.EK.Algorithm = keyAlg(ek.Public)
	cert := ek.Certificate
	// On Windows, ek.Public comes from the cached certificate. Use the key the TPM stack
	// itself reports, so a stale or wrong certificate cannot pass the key-match check.
	tpmEK := ek.Public
	if osEK, err := host.TPMEKPublic(); err != nil {
		r.Verdict.Warnings = append(r.Verdict.Warnings, "could not read EK public key from the OS: "+err.Error())
	} else if osEK != nil {
		tpmEK = osEK
		r.EK.Source = "os-tpm-stack"
	} else {
		r.EK.Source = "tpm"
	}
	switch {
	case cert != nil:
		r.EK.CertSource = "os/nv"
	case ek.CertificateURL != "":
		r.EK.CertSource = "none"
		if u := ek.CertificateURL; strings.HasPrefix(u, "https://") {
			r.EK.CertificateURL = strings.SplitN(strings.TrimPrefix(u, "https://"), "/", 2)[0]
		}
		if fetch {
			if c, err := fetchEKCert(ek.CertificateURL); err == nil {
				cert, r.EK.CertSource = c, "vendor-service"
			} else {
				r.Verdict.Warnings = append(r.Verdict.Warnings, "EK certificate fetch failed: "+err.Error())
			}
		}
	default:
		r.EK.CertSource = "none"
	}
	r.EK.Check = v.CheckEKCertificate(cert, tpmEK)
	if withFP {
		if fp, err := verifier.EKFingerprint(tpmEK); err == nil {
			r.EK.Fingerprint = hex.EncodeToString(fp[:])
		}
	}

	// --- Step 1: attestation key --------------------------------------------------------
	t := time.Now()
	akName := "shard-enroll-" + hex.EncodeToString(verifier.NewNonce()[:6])
	ak, err := tpm.NewAK(&attest.AKConfig{Name: akName, Algorithm: attest.RSA}) // RSA: immune to TPM-FAIL
	r.AK.Millis = ms(t)
	if err != nil {
		r.AK.Error = err.Error()
		return finish(r)
	}
	defer func() {
		ak.Close(tpm)
		if err := host.DeleteAK(akName); err != nil {
			fmt.Fprintln(os.Stderr, "warning: could not delete attestation key:", err)
		}
	}()
	r.AK.OK = true
	r.AK.Algorithm = akAlg(ak)
	if p, err := tpm2.DecodePublic(ak.AttestationParameters().Public); err == nil {
		r.AK.Notes = append(r.AK.Notes, fmt.Sprintf("AK nameAlg=%v", p.NameAlg))
	}
	akParams := ak.AttestationParameters()

	// --- Step 2: MakeCredential / ActivateCredential ------------------------------------
	t = time.Now()
	secret, ec, err := verifier.Challenge(tpmEK, akParams)
	if err != nil {
		r.Activate.Error = "verifier: " + err.Error()
		return finish(r)
	}
	got, err := ak.ActivateCredentialWithEK(tpm, *ec, *ek)
	r.Activate.Millis = ms(t)
	switch {
	case err != nil && runtime.GOOS == "windows" && !r.Host.Elevated:
		// Windows only lets administrators use the EK. As a standard user the Platform Crypto
		// Provider fails with TPM_RC_SIZE (0x80280095), and sending TPM2_ActivateCredential
		// directly through TBS is refused as a blocked command (0x80280400).
		r.Activate.Error = "Windows requires administrator rights to use the EK; run elevated (TPM: " + err.Error() + ")"
	case err != nil:
		r.Activate.Error = "TPM: " + err.Error()
	case !verifier.CheckActivation(secret, got):
		r.Activate.Error = "recovered secret does not match"
	default:
		r.Activate.OK = true
	}
	// Keep going after a failed activation so the report still measures the later steps;
	// the verdict below refuses enrollment regardless.

	// --- Step 4: post-quantum identity, bound by a quote --------------------------------
	r.Identity.Scheme = "SLH-DSA-SHAKE-128s"
	seed := make([]byte, identity.SeedLen)
	if _, err := rand.Read(seed); err != nil {
		r.Identity.Error = err.Error()
		return finish(r)
	}
	t = time.Now()
	idPub, idPriv, err := identity.Derive(seed, "node", 0)
	r.Identity.KeygenMillis = ms(t)
	clear(seed)
	if err != nil {
		r.Identity.Error = err.Error()
		return finish(r)
	}
	idPK, _ := identity.PublicBytes(idPub)
	r.Identity.PublicKey = hex.EncodeToString(idPK)

	nonce := verifier.NewNonce()
	binding, err := identity.BindingData(nonce, idPK)
	if err != nil {
		r.Quote.Error = err.Error()
		return finish(r)
	}
	t = time.Now()
	q, err := ak.Quote(tpm, binding, attest.HashSHA256)
	r.Quote.Millis = ms(t)
	if err != nil {
		r.Quote.Error = "TPM quote: " + err.Error()
		return finish(r)
	}
	pcrList, err := tpm.PCRs(attest.HashSHA256)
	if err != nil {
		r.Quote.Error = "read PCRs: " + err.Error()
		return finish(r)
	}
	if err := verifier.CheckQuote(akParams.Public, *q, pcrList, binding); err != nil {
		r.Quote.Error = "verifier: " + err.Error()
		return finish(r)
	}
	r.Quote.OK = true
	if wantPCRs {
		r.Quote.PCRs = map[string]string{}
		for _, p := range pcrList {
			r.Quote.PCRs[fmt.Sprintf("%02d", p.Index)] = hex.EncodeToString(p.Digest)
		}
	}

	// Proof of possession: the node signs the same verifier nonce with the identity key.
	t = time.Now()
	sig, err := identity.ProvePossession(&idPriv, rand.Reader, nonce)
	r.Identity.SignMillis = ms(t)
	if err != nil {
		r.Identity.Error = err.Error()
		return finish(r)
	}
	r.Identity.SignatureSize = len(sig)
	// Verification is fast, so time several runs for a stable figure.
	const verifyRuns = 20
	t = time.Now()
	r.Identity.PossessionOK = true
	for range verifyRuns {
		r.Identity.PossessionOK = r.Identity.PossessionOK && identity.CheckPossession(&idPub, nonce, sig)
	}
	r.Identity.VerifyMillis = ms(t) / verifyRuns

	// --- Step 5: one node per EK --------------------------------------------------------
	t = time.Now()
	err = v.Register(tpmEK, r.Identity.PublicKey)
	if err == nil {
		// A second, different identity under the same EK must be refused.
		err2 := v.Register(tpmEK, strings.Repeat("00", 32))
		if err2 == nil {
			err = fmt.Errorf("registry accepted a second identity for the same EK")
		}
	}
	r.Register.Millis = ms(t)
	r.Register.OK = err == nil
	if err != nil {
		r.Register.Error = err.Error()
	}
	return finish(r)
}

// finish computes the verdict from everything recorded so far.
func finish(r *Report) *Report {
	add := func(ok bool, reason string) {
		if !ok {
			r.Verdict.Reasons = append(r.Verdict.Reasons, reason)
		}
	}
	add(!r.TPM.Allowlist.Excluded, "TPM vendor "+r.TPM.VendorID+" is on the excluded list")
	add(r.TPM.Allowlist.Listed || r.TPM.Allowlist.Excluded, "TPM vendor "+r.TPM.VendorID+" is not on the allowlist")
	add(!r.EK.Check.WeakKeyROCA, "EK is a weak Infineon key (ROCA, CVE-2017-15361)")
	add(r.EK.Check.ChainVerified, "EK certificate not verified to an allowlisted vendor root: "+strings.Join(r.EK.Check.Problems, "; "))
	add(r.AK.OK, "attestation key creation failed: "+r.AK.Error)
	add(r.Activate.OK, "credential activation failed: "+r.Activate.Error)
	add(r.Quote.OK, "identity-binding quote failed: "+r.Quote.Error)
	add(r.Identity.PossessionOK, "identity proof of possession failed: "+r.Identity.Error)
	add(r.Register.OK, "registration failed: "+r.Register.Error)

	for _, n := range r.Host.TPMNotes {
		if strings.Contains(n, "ADV190024") || strings.Contains(strings.ToLower(n), "tpm.fail") {
			r.Verdict.Warnings = append(r.Verdict.Warnings,
				"firmware is vulnerable to TPM-FAIL (ADV190024): ECDSA keys on this TPM can leak through timing. "+
					"The AK used here is "+orDash(r.AK.Algorithm)+"; an ECC AK must be refused on this firmware.")
		}
	}
	if r.TPM.Allowlist.Kind == "discrete" {
		r.Verdict.Warnings = append(r.Verdict.Warnings, "discrete TPM: exposed to bus sniffing and interposer attacks (see known-limits)")
	}
	r.Verdict.WouldEnroll = len(r.Verdict.Reasons) == 0
	return r
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func keyAlg(k crypto.PublicKey) string {
	switch p := k.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA-%d", p.N.BitLen())
	default:
		return fmt.Sprintf("%T", k)
	}
}

func akAlg(ak *attest.AK) string {
	pub, err := attest.ParseAKPublic(ak.AttestationParameters().Public)
	if err != nil {
		return "unknown"
	}
	return keyAlg(pub.Public)
}

func fetchEKCert(url string) (*x509.Certificate, error) {
	c := &http.Client{Timeout: 15 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	return attest.ParseEKCertificate(body)
}

func printSummary(r *Report, path string) {
	mark := func(ok bool) string {
		if ok {
			return "ok  "
		}
		return "FAIL"
	}
	fmt.Printf("SHARD enrollment prototype %s\n", r.Version)
	fmt.Printf("  machine      %s %s (%s)\n", r.Host.Manufacturer, r.Host.Model, r.Host.OS)
	fmt.Printf("  TPM          %s %q firmware %s, banks %v\n", r.TPM.VendorID, r.TPM.VendorName, r.TPM.FirmwareVersion, r.TPM.PCRBanks)
	fmt.Printf("  [%s] vendor on allowlist (%s)\n", mark(r.TPM.Allowlist.Listed && !r.TPM.Allowlist.Excluded), orDash(r.TPM.Allowlist.Kind))
	fmt.Printf("  [%s] EK %s, certificate source: %s, issuer: %s\n", mark(r.EK.Check.HasCertificate), r.EK.Algorithm, r.EK.CertSource, orDash(r.EK.Check.Issuer))
	fmt.Printf("  [%s] EK chain to vendor root %s\n", mark(r.EK.Check.ChainVerified), orDash(r.EK.Check.ChainTo))
	fmt.Printf("  [%s] 1 create AK (%s)           %8.1f ms\n", mark(r.AK.OK), orDash(r.AK.Algorithm), r.AK.Millis)
	fmt.Printf("  [%s] 2 activate credential      %8.1f ms\n", mark(r.Activate.OK), r.Activate.Millis)
	fmt.Printf("  [%s] 4 quote binds identity     %8.1f ms\n", mark(r.Quote.OK), r.Quote.Millis)
	fmt.Printf("         SLH-DSA keygen %.1f ms, sign %.1f ms (%d B), verify %.1f ms\n",
		r.Identity.KeygenMillis, r.Identity.SignMillis, r.Identity.SignatureSize, r.Identity.VerifyMillis)
	fmt.Printf("  [%s] 5 one node per EK\n", mark(r.Register.OK))
	for _, w := range r.Verdict.Warnings {
		fmt.Println("  warning:", w)
	}
	if r.Verdict.WouldEnroll {
		fmt.Println("  VERDICT: would enroll")
	} else {
		fmt.Println("  VERDICT: would NOT enroll")
		for _, reason := range r.Verdict.Reasons {
			fmt.Println("   -", reason)
		}
	}
	fmt.Println("  report:", path)
	fmt.Println("  Share it: attach the report to a Hardware report on the SHARD repository.")
	fmt.Println("  It holds no EK key or serial number; see docs/test-your-hardware.")
}
