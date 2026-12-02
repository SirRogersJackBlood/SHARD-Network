package devnet

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shard/node/internal/verifier"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	allow := filepath.Join(dir, "allowlist.json")
	os.WriteFile(allow, []byte(`{"version":1,"vendors":[{"name":"Intel PTT","tcg_vendor_id":"INTC","kind":"firmware"}],
		"excluded":[{"name":"VMware","tcg_vendor_id":"VMW","kind":"virtual"}]}`), 0o644)
	v, err := verifier.Load(allow, filepath.Join(dir, "roots"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{DataPath: filepath.Join(dir, "state.json"), EpochSeconds: 60, ChainID: "test",
		RelayTarget: 0.95, RelayWindow: 10, BudgetPerEpoch: 100, Alpha: 0.6, Rho: 2,
		MinSelfBond: 10_000, DelegationCap: 40_000, GenesisLockDays: 90, CommissionMax: 0.2, GenesisCohortSize: 1000},
		v, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, ts
}

func post(t *testing.T, url, body string) (int, string) {
	t.Helper()
	r, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

func TestEnrollRejectsBadInput(t *testing.T) {
	_, ts := newTestServer(t)
	cases := []struct{ body, want string }{
		{`{"operator":"not-an-address","ek_public":"","ak":{},"tpm":{"vendor_id":"INTC"}}`, "EVM address"},
		{`{"operator":"0x0000000000000000000000000000000000000001","ek_public":"","ak":{},"tpm":{"vendor_id":"VMW"}}`, "excluded"},
		{`{"operator":"0x0000000000000000000000000000000000000001","ek_public":"","ak":{},"tpm":{"vendor_id":"ZZZZ"}}`, "not on the allowlist"},
		{`{"operator":"0x0000000000000000000000000000000000000001","bogus":1}`, "unknown field"},
	}
	for _, c := range cases {
		code, body := post(t, ts.URL+"/v1/enroll/start", c.body)
		if code < 400 || !strings.Contains(body, c.want) {
			t.Errorf("want error containing %q, got %d %s", c.want, code, body)
		}
	}
	if code, _ := post(t, ts.URL+"/v1/enroll/finish", `{"session":"nope"}`); code != 400 {
		t.Errorf("unknown session: got %d", code)
	}
}

func TestEpochNoncesDifferAndAreStable(t *testing.T) {
	s, _ := newTestServer(t)
	if bytes.Equal(s.nonce(1), s.nonce(2)) {
		t.Fatal("epochs share a nonce")
	}
	if !bytes.Equal(s.nonce(5), s.nonce(5)) {
		t.Fatal("nonce for an epoch changed")
	}
	if len(s.nonce(1)) != 32 {
		t.Fatal("nonce must be 32 bytes")
	}
}

func TestQuoteForUnknownNode(t *testing.T) {
	_, ts := newTestServer(t)
	if code, _ := post(t, ts.URL+"/v1/nodes/0000000000000000/quote", `{"epoch":0,"quote":{"quote":"","signature":"","pcrs":[]}}`); code != 404 {
		t.Fatalf("got %d", code)
	}
}

func addNode(s *Server, id string, enrolled uint64, quoted ...uint64) *NodeRecord {
	rec := &NodeRecord{ID: id, Operator: "0xabc", Tier: "Node", EnrolledEpoch: enrolled}
	for _, e := range quoted {
		rec.recordQuote(e)
	}
	s.st.Nodes[id] = rec
	return rec
}

func TestRelayTier(t *testing.T) {
	s, _ := newTestServer(t)
	all := make([]uint64, 0, 10)
	for e := uint64(0); e < 10; e++ {
		all = append(all, e)
	}
	full := addNode(s, "full", 0, all...)
	if !s.isRelayAt(full, 9) {
		t.Fatal("100% uptime over a full window should qualify")
	}
	if s.isRelayAt(full, 8) {
		// window not yet full at epoch 8 (9 epochs since enrollment)
		t.Fatal("must not qualify before the window is full")
	}
	gappy := addNode(s, "gappy", 0, 0, 1, 2, 3, 4, 5, 6, 7) // 8 of 10
	if s.isRelayAt(gappy, 9) {
		t.Fatal("80% uptime must not qualify for a 95% target")
	}
	s.updateTier(full, 9)
	if full.Tier != "Relay" || len(full.Events) != 1 || full.Events[0].Kind != "tier-up" {
		t.Fatalf("tier change not recorded: %+v", full)
	}
}

func TestRewardsSplitByWeight(t *testing.T) {
	s, ts := newTestServer(t)
	// Put genesis 11.5 epochs in the past so epochs 0..11 exist.
	s.st.Genesis = time.Now().Add(-11*time.Minute - 30*time.Second) // current epoch is 11
	all := []uint64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	addNode(s, "relay", 0, all...)
	addNode(s, "node", 0, 11)
	r, err := http.Get(ts.URL + "/v1/nodes/relay/rewards?epochs=1")
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	json.NewDecoder(r.Body).Decode(&out)
	r.Body.Close()
	if len(out) != 1 {
		t.Fatalf("got %d epochs", len(out))
	}
	got, _ := new(big.Int).SetString(out[0]["availability"].(string), 10)
	// α·B = 60 SHRD; weights relay 2, node 1 => relay gets 40 SHRD.
	want := new(big.Int).Mul(big.NewInt(40), new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil))
	if got.Cmp(want) != 0 {
		t.Fatalf("relay reward %s, want about %s", got, want)
	}
}

func TestReadOnlyAPIAllowsAnyOrigin(t *testing.T) {
	_, ts := newTestServer(t)
	r, err := http.Get(ts.URL + "/v1/network")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("console on another origin could not read the API")
	}
	r2, _ := http.Get(ts.URL + "/v1/pool")
	var pool map[string]any
	json.NewDecoder(r2.Body).Decode(&pool)
	r2.Body.Close()
	if pool["status"] != "running" {
		t.Fatalf("pool: %v", pool)
	}
}

func TestCachesAndTiersArePublished(t *testing.T) {
	_, ts := newTestServer(t)
	r, err := http.Get(ts.URL + "/v1/blackfrost/caches")
	if err != nil {
		t.Fatal(err)
	}
	var caches []any
	if err := json.NewDecoder(r.Body).Decode(&caches); err != nil || caches == nil {
		t.Fatalf("caches must be a JSON list, even when empty: %v", err)
	}
	r.Body.Close()
	r2, _ := http.Get(ts.URL + "/v1/blackfrost/stats")
	var stats struct {
		Pool struct {
			CacheTiers []struct {
				Months int    `json:"months"`
				Index  string `json:"index"`
			} `json:"cache_tiers"`
		} `json:"pool"`
	}
	json.NewDecoder(r2.Body).Decode(&stats)
	r2.Body.Close()
	if len(stats.Pool.CacheTiers) != 4 || stats.Pool.CacheTiers[3].Months != 14 || stats.Pool.CacheTiers[0].Index != "1.000000" {
		t.Fatalf("cache tiers: %+v", stats.Pool.CacheTiers)
	}
}

// Audit finding: a TPM's self-reported vendor must match the vendor its EK chain names.
func TestVendorLabelMustMatchEKChain(t *testing.T) {
	if err := checkVendorLabel("INTC", verifier.EKCheck{Vendor: "INTC"}); err != nil {
		t.Fatal(err)
	}
	if checkVendorLabel("IFX", verifier.EKCheck{Vendor: "INTC"}) == nil {
		t.Fatal("an Intel EK was accepted under an Infineon label")
	}
	if checkVendorLabel("INTC", verifier.EKCheck{}) == nil {
		t.Fatal("an EK with no known root vendor was accepted")
	}
}

// Audit finding: the TPM-FAIL rule must not depend on the applicant's own notes.
func TestTPMFailRuleUsesTheAuthenticatedVendor(t *testing.T) {
	if !tpmFailRisk("INTC", nil) || !tpmFailRisk("STM", nil) {
		t.Fatal("Intel or STMicro TPM treated as safe for ECC keys because the OS notes were omitted")
	}
	if tpmFailRisk("AMD", nil) || tpmFailRisk("IFX", nil) {
		t.Fatal("vendor without TPM-FAIL flagged")
	}
	if !tpmFailRisk("AMD", []string{"ADV190024"}) {
		t.Fatal("an OS warning should still add caution")
	}
}
