// Package devnet is a single-process verifier for a local SHARD test network. It runs the
// enrollment protocol, issues an unpredictable challenge every epoch, checks each node's TPM
// quote, tracks uptime and the Relay tier, and serves the read-only operator API
// (docs/operator-api.md) and the validator-pool list.
//
// It is a development tool. A real network replaces its secret-derived epoch nonces with a
// public randomness beacon and its in-process registry with chain state.
package devnet

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/go-attestation/attest"

	"shard/node/blackfrost"
	"shard/node/internal/identity"
	"shard/node/internal/protocol"
	"shard/node/internal/verifier"
)

// Config sets the devnet's parameters. Values mirror docs/node-incentives.md, scaled down so
// behaviour shows up in minutes instead of weeks.
type Config struct {
	DataPath          string
	EpochSeconds      int
	ChainID           string
	RelayTarget       float64 // e.g. 0.95
	RelayWindow       uint64  // epochs
	BudgetPerEpoch    int64   // whole SHRD (devnet units) per epoch
	Alpha             float64 // availability share of the pool
	Rho               float64 // Relay availability weight
	MinSelfBond       int64   // whole SHRD, for display
	DelegationCap     int64   // whole SHRD, for display
	GenesisLockDays   int
	CommissionMax     float64
	GenesisCohortSize int
}

// Server is the devnet verifier.
type Server struct {
	cfg      Config
	v        *verifier.Verifier
	mu       sync.Mutex
	st       *State
	secret   []byte
	sessions map[string]*session
	log      *log.Logger
	reserve  *blackfrost.Pool
}

type session struct {
	created  time.Time
	start    protocol.EnrollStart
	ekPub    crypto.PublicKey
	ekCheck  verifier.EKCheck
	secret   []byte
	nonce    []byte
	akPublic []byte
}

var evmAddress = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

const quoteGrace = 5 * time.Second

// New loads (or creates) devnet state and returns a server.
func New(cfg Config, v *verifier.Verifier, logger *log.Logger) (*Server, error) {
	st, err := loadState(cfg.DataPath)
	if err != nil {
		return nil, err
	}
	secret, err := hex.DecodeString(st.Secret)
	if err != nil || len(secret) != 32 {
		return nil, errors.New("devnet: bad secret in state file")
	}
	// The private-transfer pool lives in memory: a restarted devnet starts with an empty pool.
	// Every transaction carries a Stwo proof, checked with the shard-spend tool.
	poolCfg := blackfrost.DefaultConfig
	if tool, err := blackfrost.FindSpendTool(); err == nil {
		poolCfg.Verifier = tool
		logger.Printf("private transfers: verifying proofs with %s", tool.Path)
	} else {
		logger.Printf("private transfers DISABLED: %v", err)
	}
	return &Server{cfg: cfg, v: v, st: st, secret: secret, sessions: map[string]*session{}, log: logger,
		reserve: blackfrost.NewPool(poolCfg)}, nil
}

// StartBlackfrost settles the Blackfrost pool at every epoch boundary until the process exits.
func (s *Server) StartBlackfrost() { go s.blackfrostLoop() }

// ---- epochs -------------------------------------------------------------------------------

func (s *Server) epochAt(t time.Time) uint64 {
	d := t.Sub(s.st.Genesis)
	if d < 0 {
		return 0
	}
	return uint64(d / (time.Duration(s.cfg.EpochSeconds) * time.Second))
}

func (s *Server) currentEpoch() uint64 { return s.epochAt(time.Now()) }

func (s *Server) epochEnds(e uint64) time.Time {
	return s.st.Genesis.Add(time.Duration(e+1) * time.Duration(s.cfg.EpochSeconds) * time.Second)
}

// nonce is HMAC-SHA256(secret, "SHRD-devnet-epoch" ‖ epoch). Nodes cannot predict it before the
// epoch starts. A real network uses a public randomness beacon instead.
func (s *Server) nonce(epoch uint64) []byte {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte("SHRD-devnet-epoch"))
	m.Write([]byte(strconv.FormatUint(epoch, 10)))
	return m.Sum(nil)
}

// ---- HTTP plumbing ------------------------------------------------------------------------

// Handler returns the HTTP routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/enroll/start", s.enrollStart)
	mux.HandleFunc("POST /v1/enroll/finish", s.enrollFinish)
	mux.HandleFunc("GET /v1/epoch", s.epoch)
	mux.HandleFunc("POST /v1/nodes/{id}/quote", s.quote)
	// Read-only operator API and pool list, readable from any origin.
	mux.HandleFunc("GET /v1/network", s.network)
	mux.HandleFunc("GET /v1/operators/{address}/nodes", s.operatorNodes)
	mux.HandleFunc("GET /v1/nodes/{id}", s.node)
	mux.HandleFunc("GET /v1/nodes/{id}/stake", s.stake)
	mux.HandleFunc("GET /v1/nodes/{id}/rewards", s.rewards)
	mux.HandleFunc("GET /v1/nodes/{id}/events", s.events)
	mux.HandleFunc("GET /v1/pool", s.pool)
	s.blackfrostRoutes(mux)
	return withCORS(mux)
}

func withCORS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, format string, args ...any) {
	writeJSON(w, code, protocol.Error{Error: fmt.Sprintf(format, args...)})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// ---- enrollment ---------------------------------------------------------------------------

func (s *Server) enrollStart(w http.ResponseWriter, r *http.Request) {
	var req protocol.EnrollStart
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, "bad request: %v", err)
		return
	}
	if !evmAddress.MatchString(req.Operator) {
		fail(w, 400, "operator must be an EVM address (0x followed by 40 hex characters)")
		return
	}
	if len(req.Name) > 32 {
		fail(w, 400, "name must be at most 32 characters")
		return
	}
	vendor := s.v.CheckVendor(req.TPM.VendorID)
	if vendor.Excluded {
		fail(w, 403, "TPM vendor %s is excluded (virtual or software TPM)", vendor.VendorID)
		return
	}
	if !vendor.Listed {
		fail(w, 403, "TPM vendor %q is not on the allowlist", vendor.VendorID)
		return
	}
	ekPub, err := x509.ParsePKIXPublicKey(req.EKPublic)
	if err != nil {
		fail(w, 400, "bad EK public key: %v", err)
		return
	}
	var cert *x509.Certificate
	if len(req.EKCert) > 0 {
		if cert, err = attest.ParseEKCertificate(req.EKCert); err != nil {
			fail(w, 400, "bad EK certificate: %v", err)
			return
		}
	}
	check := s.v.CheckEKCertificate(cert, ekPub)
	if !check.ChainVerified || !check.KeyMatches || check.WeakKeyROCA {
		fail(w, 403, "EK not accepted: %s", strings.Join(check.Problems, "; "))
		return
	}
	if err := checkVendorLabel(vendor.VendorID, check); err != nil {
		fail(w, 403, "%v", err)
		return
	}
	fp, err := verifier.EKFingerprint(ekPub)
	if err != nil {
		fail(w, 400, "EK: %v", err)
		return
	}
	s.mu.Lock()
	existing, taken := s.st.EKs[hex.EncodeToString(fp[:])]
	s.mu.Unlock()
	if taken {
		fail(w, 409, "this TPM is already enrolled as node %s (one node per TPM)", existing)
		return
	}
	ak := attest.AttestationParameters{Public: req.AK.Public, UseTCSDActivationFormat: req.AK.UseTCSDActivationFormat,
		CreateData: req.AK.CreateData, CreateAttestation: req.AK.CreateAttestation, CreateSignature: req.AK.CreateSignature}
	secret, ec, err := verifier.Challenge(ekPub, ak)
	if err != nil {
		fail(w, 400, "attestation key rejected: %v", err)
		return
	}
	pub, err := attest.ParseAKPublic(ak.Public)
	if err != nil {
		fail(w, 400, "attestation key: %v", err)
		return
	}
	if _, isRSA := pub.Public.(*rsa.PublicKey); !isRSA && tpmFailRisk(check.Vendor, req.TPM.OSNotes) {
		fail(w, 403, "ECC attestation keys are refused for %s TPMs, whose firmware has had the TPM-FAIL flaw; use an RSA key", check.Vendor)
		return
	}
	sess := &session{created: time.Now(), start: req, ekPub: ekPub, ekCheck: check, secret: secret,
		nonce: verifier.NewNonce(), akPublic: ak.Public}
	id := randomHex(16)
	s.mu.Lock()
	for k, old := range s.sessions { // drop stale sessions
		if time.Since(old.created) > 5*time.Minute {
			delete(s.sessions, k)
		}
	}
	s.sessions[id] = sess
	s.mu.Unlock()
	writeJSON(w, 200, protocol.EnrollChallenge{Session: id, Credential: ec.Credential, Secret: ec.Secret, Nonce: sess.nonce})
}

// checkVendorLabel requires the vendor a TPM reports to match the vendor its EK certificate
// chains to. The report alone is not authenticated, so it must never select the allowlist entry.
func checkVendorLabel(reported string, check verifier.EKCheck) error {
	if check.Vendor == "" {
		return fmt.Errorf("EK certificate chains to a root with no known vendor")
	}
	if !strings.EqualFold(strings.TrimSpace(reported), check.Vendor) {
		return fmt.Errorf("the TPM reports vendor %q but its EK certificate chains to a %s root", reported, check.Vendor)
	}
	return nil
}

// tpmFailVendors had firmware with the TPM-FAIL timing flaw in ECDSA signing (tpm.fail):
// Intel PTT and STMicroelectronics. Firmware versions cannot be authenticated at enrollment,
// so ECC attestation keys are refused for these vendors whatever the OS reports.
var tpmFailVendors = map[string]bool{"INTC": true, "STM": true}

// tpmFailRisk is true for an authenticated TPM-FAIL vendor, or when the OS itself flags the
// flaw (that report can only add caution, never remove it).
func tpmFailRisk(vendor string, notes []string) bool {
	return tpmFailVendors[vendor] || hasTPMFail(notes)
}

func hasTPMFail(notes []string) bool {
	for _, n := range notes {
		if strings.Contains(n, "ADV190024") || strings.Contains(strings.ToLower(n), "tpm.fail") {
			return true
		}
	}
	return false
}

func toAttestPCRs(in []protocol.PCR) []attest.PCR {
	out := make([]attest.PCR, len(in))
	for i, p := range in {
		out[i] = attest.PCR{Index: p.Index, Digest: p.Digest, DigestAlg: crypto.SHA256}
	}
	return out
}

func (s *Server) enrollFinish(w http.ResponseWriter, r *http.Request) {
	var req protocol.EnrollFinish
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, "bad request: %v", err)
		return
	}
	s.mu.Lock()
	sess := s.sessions[req.Session]
	delete(s.sessions, req.Session)
	s.mu.Unlock()
	if sess == nil || time.Since(sess.created) > 5*time.Minute {
		fail(w, 400, "unknown or expired enrollment session; start again")
		return
	}
	if !verifier.CheckActivation(sess.secret, req.ActivationSecret) {
		fail(w, 403, "credential activation failed: the attestation key is not in the TPM that owns this EK")
		return
	}
	idPub, err := identity.ParsePublic(req.IdentityPK)
	if err != nil {
		fail(w, 400, "identity key: %v", err)
		return
	}
	binding, err := identity.BindingData(sess.nonce, req.IdentityPK)
	if err != nil {
		fail(w, 400, "%v", err)
		return
	}
	q := attest.Quote{Quote: req.Quote.Quote, Signature: req.Quote.Signature}
	if err := verifier.CheckQuote(sess.akPublic, q, toAttestPCRs(req.Quote.PCRs), binding); err != nil {
		fail(w, 403, "identity-binding quote rejected: %v", err)
		return
	}
	if !identity.CheckPossession(&idPub, sess.nonce, req.PossessionSig) {
		fail(w, 403, "proof of possession failed: the node does not hold this identity key")
		return
	}
	if err := s.v.Register(sess.ekPub, hex.EncodeToString(req.IdentityPK)); err != nil {
		fail(w, 409, "%v", err)
		return
	}
	fp, _ := verifier.EKFingerprint(sess.ekPub)
	vendor := s.v.CheckVendor(sess.start.TPM.VendorID)
	epoch := s.currentEpoch()
	rec := &NodeRecord{
		ID: protocol.NodeID(req.IdentityPK), Operator: strings.ToLower(sess.start.Operator), Name: sess.start.Name,
		EKFingerprint: hex.EncodeToString(fp[:]), AKPublic: sess.akPublic, IdentityPK: req.IdentityPK,
		VendorID: vendor.VendorID, Vendor: vendor.Name, Kind: vendor.Kind, Firmware: sess.start.TPM.Firmware,
		TPMFail: tpmFailRisk(sess.ekCheck.Vendor, sess.start.TPM.OSNotes), EnrolledEpoch: epoch, EnrolledAt: time.Now().UTC(), Tier: "Node",
		Events: []Event{{Epoch: epoch, At: time.Now().UTC(), Kind: "enrolled", Detail: "TPM enrolled on devnet (no stake on devnet)"}},
	}
	s.mu.Lock()
	if other, taken := s.st.EKs[rec.EKFingerprint]; taken {
		s.mu.Unlock()
		fail(w, 409, "this TPM is already enrolled as node %s", other)
		return
	}
	s.st.Nodes[rec.ID] = rec
	s.st.EKs[rec.EKFingerprint] = rec.ID
	err = saveState(s.cfg.DataPath, s.st)
	s.mu.Unlock()
	if err != nil {
		fail(w, 500, "saving state: %v", err)
		return
	}
	s.log.Printf("enrolled node %s (%s, %s) for operator %s", rec.ID, rec.Name, rec.Vendor, rec.Operator)
	res := protocol.EnrollResult{NodeID: rec.ID, Epoch: epoch}
	if rec.TPMFail {
		res.Warnings = append(res.Warnings, "this TPM vendor's firmware has had the TPM-FAIL flaw; accepted because the attestation key is RSA")
	}
	writeJSON(w, 200, res)
}

// ---- epoch challenges ---------------------------------------------------------------------

func (s *Server) epoch(w http.ResponseWriter, _ *http.Request) {
	e := s.currentEpoch()
	writeJSON(w, 200, protocol.Epoch{Epoch: e, Nonce: s.nonce(e), EpochSeconds: s.cfg.EpochSeconds,
		EndsAt: s.epochEnds(e).UTC().Format(time.RFC3339)})
}

func (s *Server) quote(w http.ResponseWriter, r *http.Request) {
	var req protocol.EpochQuote
	if err := readJSON(r, &req); err != nil {
		fail(w, 400, "bad request: %v", err)
		return
	}
	id := r.PathValue("id")
	s.mu.Lock()
	rec := s.st.Nodes[id]
	s.mu.Unlock()
	if rec == nil {
		fail(w, 404, "unknown node %s", id)
		return
	}
	// Accept the current epoch, or the previous one within a short grace period, so a quote
	// that crosses an epoch boundary in flight is not lost.
	cur := s.currentEpoch()
	late := req.Epoch+1 == cur && time.Since(s.epochEnds(req.Epoch)) < quoteGrace
	if req.Epoch != cur && !late {
		fail(w, 409, "quote is for epoch %d but the current epoch is %d", req.Epoch, cur)
		return
	}
	binding, err := protocol.EpochBinding(req.Epoch, s.nonce(req.Epoch), rec.IdentityPK)
	if err != nil {
		fail(w, 400, "%v", err)
		return
	}
	q := attest.Quote{Quote: req.Quote.Quote, Signature: req.Quote.Signature}
	if err := verifier.CheckQuote(rec.AKPublic, q, toAttestPCRs(req.Quote.PCRs), binding); err != nil {
		fail(w, 403, "quote rejected: %v", err)
		return
	}
	s.mu.Lock()
	isNew := rec.recordQuote(req.Epoch)
	rec.LastQuoteAt = time.Now().UTC()
	s.updateTier(rec, req.Epoch)
	err = saveState(s.cfg.DataPath, s.st)
	s.mu.Unlock()
	if err != nil {
		fail(w, 500, "saving state: %v", err)
		return
	}
	if isNew {
		s.log.Printf("epoch %d: quote accepted from %s", req.Epoch, rec.ID)
	}
	writeJSON(w, 200, map[string]any{"accepted": true, "epoch": req.Epoch, "tier": rec.Tier})
}

// relayWindow returns (epochs in window, quotes in window) ending at epoch e.
func (s *Server) relayWindow(rec *NodeRecord, e uint64) (uint64, int) {
	if e < rec.EnrolledEpoch {
		return 0, 0
	}
	span := e - rec.EnrolledEpoch + 1
	if span > s.cfg.RelayWindow {
		span = s.cfg.RelayWindow
	}
	return span, rec.quotedIn(e-span+1, e)
}

func (s *Server) isRelayAt(rec *NodeRecord, e uint64) bool {
	span, q := s.relayWindow(rec, e)
	return span >= s.cfg.RelayWindow && float64(q)/float64(span) >= s.cfg.RelayTarget
}

// updateTier must be called with s.mu held.
func (s *Server) updateTier(rec *NodeRecord, e uint64) {
	tier := "Node"
	if s.isRelayAt(rec, e) {
		tier = "Relay"
	}
	if tier == rec.Tier {
		return
	}
	span, q := s.relayWindow(rec, e)
	kind, detail := "tier-down", fmt.Sprintf("Dropped to Node: %.1f%% uptime over %d epochs", 100*float64(q)/float64(span), span)
	if tier == "Relay" {
		kind, detail = "tier-up", fmt.Sprintf("Qualified as a Relay: %.1f%% uptime over %d epochs", 100*float64(q)/float64(span), span)
	}
	rec.Tier = tier
	rec.Events = append(rec.Events, Event{Epoch: e, At: time.Now().UTC(), Kind: kind, Detail: detail})
}

// ---- operator API -------------------------------------------------------------------------

func shrd(whole int64) string {
	return new(big.Int).Mul(big.NewInt(whole), new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)).String()
}

func (s *Server) network(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"chain_id": s.cfg.ChainID, "epoch": s.currentEpoch(), "epoch_seconds": s.cfg.EpochSeconds,
		"params": map[string]any{
			"min_self_bond": shrd(s.cfg.MinSelfBond), "delegation_cap": shrd(s.cfg.DelegationCap),
			"relay_uptime_target": s.cfg.RelayTarget, "relay_window_epochs": s.cfg.RelayWindow,
			"genesis_bond_lock_days": s.cfg.GenesisLockDays, "commission_max": s.cfg.CommissionMax,
		},
	})
}

// nodeView renders a record in the operator-API shape. Call with s.mu held.
func (s *Server) nodeView(rec *NodeRecord) map[string]any {
	e := s.currentEpoch()
	status := "missed-quote"
	if rec.quoted(e) || (e > 0 && rec.quoted(e-1)) || e == rec.EnrolledEpoch {
		status = "attested"
	}
	thirty := uint64(30*24*3600) / uint64(s.cfg.EpochSeconds)
	from := rec.EnrolledEpoch
	if e+1 > thirty && e+1-thirty > from {
		from = e + 1 - thirty
	}
	uptime := float64(rec.quotedIn(from, e)) / float64(e-from+1)
	span, q := s.relayWindow(rec, e)
	inWindow := 0.0
	if span > 0 {
		inWindow = float64(q) / float64(span)
	}
	var lastQuoteEpoch uint64
	if len(rec.Quotes) > 0 {
		lastQuoteEpoch = rec.Quotes[len(rec.Quotes)-1]
	}
	return map[string]any{
		"id": rec.ID, "operator": rec.Operator, "name": rec.Name, "status": status, "tier": rec.Tier,
		"attestation": map[string]any{
			"vendor": rec.Vendor, "kind": rec.Kind, "firmware": rec.Firmware, "ek_chain_verified": true,
			"roca_weak": false, "tpm_fail_warning": rec.TPMFail, "image_match": nil,
			"last_quote_epoch": lastQuoteEpoch, "last_quote_at": rec.LastQuoteAt.Format(time.RFC3339),
		},
		"uptime_30d": uptime,
		"relay": map[string]any{"uptime_in_window": inWindow, "epochs_in_window": span,
			"qualified": span >= s.cfg.RelayWindow && inWindow >= s.cfg.RelayTarget},
		"committees_this_epoch": 0,
	}
}

func (s *Server) lookup(w http.ResponseWriter, r *http.Request) *NodeRecord {
	rec := s.st.Nodes[r.PathValue("id")]
	if rec == nil {
		fail(w, 404, "unknown node")
	}
	return rec
}

func (s *Server) operatorNodes(w http.ResponseWriter, r *http.Request) {
	addr := strings.ToLower(r.PathValue("address"))
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []map[string]any{}
	for _, rec := range s.st.Nodes {
		if rec.Operator == addr {
			out = append(out, s.nodeView(rec))
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) node(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec := s.lookup(w, r); rec != nil {
		writeJSON(w, 200, s.nodeView(rec))
	}
}

func (s *Server) stake(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec := s.lookup(w, r); rec != nil {
		// The devnet has no token, so there is no stake to report.
		writeJSON(w, 200, map[string]any{"self_bond": "0", "delegated": "0", "delegators": 0, "commission": 0,
			"unbonding": []any{}})
	}
}

// rewards applies the availability formula from docs/node-incentives.md to devnet quotes:
// α·B is shared among nodes that quoted in each epoch, weighted ρ for Relays. Work is not
// measured on devnet, so the work share is zero.
func (s *Server) rewards(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.URL.Query().Get("epochs"))
	if n <= 0 || n > 500 {
		n = 48
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.lookup(w, r)
	if rec == nil {
		return
	}
	cur := s.currentEpoch()
	// Exact arithmetic: α·B in base units as a rational, split by weight, then truncated.
	alpha, _ := new(big.Rat).SetString(strconv.FormatFloat(s.cfg.Alpha, 'f', -1, 64))
	unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	pool := new(big.Rat).Mul(alpha, new(big.Rat).SetInt(new(big.Int).Mul(big.NewInt(s.cfg.BudgetPerEpoch), unit)))
	out := []map[string]any{}
	for i := n - 1; i >= 0; i-- {
		if uint64(i) > cur {
			continue
		}
		e := cur - uint64(i)
		if e < rec.EnrolledEpoch {
			continue
		}
		reward := big.NewInt(0)
		if rec.quoted(e) {
			rho, _ := new(big.Rat).SetString(strconv.FormatFloat(s.cfg.Rho, 'f', -1, 64))
			total, mine := new(big.Rat), new(big.Rat)
			for _, other := range s.st.Nodes {
				if !other.quoted(e) {
					continue
				}
				wt := big.NewRat(1, 1)
				if s.isRelayAt(other, e) {
					wt = rho
				}
				total.Add(total, wt)
				if other.ID == rec.ID {
					mine.Set(wt)
				}
			}
			share := new(big.Rat).Mul(pool, new(big.Rat).Quo(mine, total))
			reward.Quo(share.Num(), share.Denom())
		}
		out = append(out, map[string]any{"epoch": e, "availability": reward.String(), "work": "0", "commission_kept": "0"})
	}
	writeJSON(w, 200, out)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.lookup(w, r)
	if rec == nil {
		return
	}
	cur := s.currentEpoch()
	all := append([]Event(nil), rec.Events...)
	// Missed quotes in recent closed epochs are derived from the quote record.
	for e := cur; e > rec.EnrolledEpoch+1 && cur-e < uint64(limit)*4; e-- {
		if closed := e - 1; !rec.quoted(closed) {
			all = append(all, Event{Epoch: closed, At: s.epochEnds(closed), Kind: "missed-quote", Detail: "No quote this epoch. No penalty."})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Epoch > all[j].Epoch })
	if len(all) > limit {
		all = all[:limit]
	}
	out := make([]map[string]any, 0, len(all))
	for _, e := range all {
		out = append(out, map[string]any{"epoch": e.Epoch, "at": e.At.Format(time.RFC3339), "kind": e.Kind, "detail": e.Detail})
	}
	writeJSON(w, 200, out)
}

// pool serves the validator-pool list in the same shape as site/data/validators.json.
func (s *Server) pool(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	nodes := []map[string]any{}
	for _, rec := range s.st.Nodes {
		view := s.nodeView(rec)
		status := "not eligible yet"
		if rec.Tier == "Relay" {
			status = "qualifying"
		}
		nodes = append(nodes, map[string]any{
			"id": rec.ID, "operator": rec.Name, "vendor": rec.Vendor, "kind": rec.Kind, "tier": rec.Tier,
			"uptime_30d": float64(int(view["uptime_30d"].(float64)*1000)) / 10, "genesis_bond": map[string]any{"status": status},
		})
	}
	writeJSON(w, 200, map[string]any{
		"network": s.cfg.ChainID, "status": "running", "updated": time.Now().UTC().Format(time.RFC3339),
		"genesis_bonds": map[string]any{"cohort_size": s.cfg.GenesisCohortSize, "bond_shrd": s.cfg.MinSelfBond, "lock_days": s.cfg.GenesisLockDays},
		"nodes":         nodes,
	})
}
