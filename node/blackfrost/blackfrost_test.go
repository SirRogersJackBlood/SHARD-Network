package blackfrost

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// witnessProofs is a TEST DOUBLE for shard-spend: its "proof" is the prove request itself, and
// verifying recomputes the circuit's relations natively. It keeps the pool's tests independent
// of the Rust toolchain; TestRealProofs runs the real prover and verifier.
type witnessProofs struct{}

func (witnessProofs) Prove(req ProveRequest) (json.RawMessage, error) { return json.Marshal(req) }

func (witnessProofs) Verify(st Statement, proof json.RawMessage) error {
	var req ProveRequest
	if err := json.Unmarshal(proof, &req); err != nil {
		return err
	}
	if !reflect.DeepEqual(req.Statement, st) {
		return errors.New("proof was made for a different statement")
	}
	return checkWitness(req)
}

func unhex(s string) (d [32]byte) {
	b, _ := hex.DecodeString(s)
	copy(d[:], b)
	return
}

func checkWitness(req ProveRequest) error {
	st := req.Statement
	if len(req.Spends) != len(st.Nullifiers) || len(req.Outputs) != len(st.Commitments) || len(req.Claims) != len(st.Claims) {
		return errors.New("shape mismatch")
	}
	for j, c := range req.Claims {
		if CacheTag(unhex(c.CK)) != unhex(st.Claims[j]) {
			return errors.New("cache key does not match its tag")
		}
	}
	in, out := st.PublicIn, st.PublicOut
	for i, s := range req.Spends {
		nk := unhex(s.NK)
		cm := noteCommitment(s.Value, OwnerTag(nk), unhex(s.Rho), unhex(s.R))
		path := Path{Position: s.Position}
		for l := range path.Siblings {
			path.Siblings[l] = unhex(s.Siblings[l])
		}
		if path.Root(cm) != unhex(st.Anchor) {
			return errors.New("path does not lead to the anchor")
		}
		if Nullifier(nk, cm, s.Position) != unhex(st.Nullifiers[i]) {
			return errors.New("nullifier does not match")
		}
		in += s.Value
	}
	for k, o := range req.Outputs {
		if noteCommitment(o.Value, unhex(o.Owner), unhex(o.Rho), unhex(o.R)) != unhex(st.Commitments[k]) {
			return errors.New("commitment does not match")
		}
		out += o.Value
	}
	if in != out {
		return errors.New("value does not balance")
	}
	return nil
}

func walletWith(t *testing.T, pr Prover) *Wallet {
	t.Helper()
	sk, err := NewSpendingKey()
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWallet(sk)
	if err != nil {
		t.Fatal(err)
	}
	w.Prover = pr
	return w
}

func wallet(t *testing.T) *Wallet { return walletWith(t, witnessProofs{}) }

func newPool(cfg Config) *Pool {
	cfg.Verifier = witnessProofs{}
	return NewPool(cfg)
}

func TestKeysAreDeterministicAndSeparate(t *testing.T) {
	var sk SpendingKey
	sk[0] = 7
	a, _ := sk.ViewingKey()
	b, _ := sk.ViewingKey()
	if !bytes.Equal(a.Address().MLKEM, b.Address().MLKEM) || a.Address().Owner != b.Address().Owner {
		t.Fatal("same spending key gave different addresses")
	}
	if len(a.Address().MLKEM) != 1184 || len(a.Address().X25519) != 32 {
		t.Fatal("unexpected key sizes")
	}
	sk[0] = 8
	c, _ := sk.ViewingKey()
	if c.Address().Owner == a.Address().Owner {
		t.Fatal("different spending keys share an owner tag")
	}
}

func TestEncryptionOnlyOpensForRecipient(t *testing.T) {
	alice, bob := wallet(t), wallet(t)
	n, _ := NewNote(5*Scale, bob.VK.Address().Owner)
	ct, err := Encrypt(n, bob.VK.Address())
	if err != nil {
		t.Fatal(err)
	}
	got, err := bob.VK.Decrypt(ct, n.Commitment())
	if err != nil || got != n {
		t.Fatalf("recipient could not open: %v", err)
	}
	if _, err := alice.VK.Decrypt(ct, n.Commitment()); err != ErrNotMine {
		t.Fatal("non-recipient opened the note")
	}
	other, _ := NewNote(1, bob.VK.Address().Owner)
	if _, err := bob.VK.Decrypt(ct, other.Commitment()); err != ErrNotMine {
		t.Fatal("ciphertext accepted for a different commitment")
	}
	ct.Box[0] ^= 1
	if _, err := bob.VK.Decrypt(ct, n.Commitment()); err != ErrNotMine {
		t.Fatal("tampered ciphertext accepted")
	}
}

func TestViewingKeyExportCanReadButNotSpend(t *testing.T) {
	bob := wallet(t)
	exported, err := ImportViewingKey(bob.VK.Export())
	if err != nil {
		t.Fatal(err)
	}
	n, _ := NewNote(3*Scale, bob.VK.Address().Owner)
	ct, _ := Encrypt(n, bob.VK.Address())
	if got, err := exported.Decrypt(ct, n.Commitment()); err != nil || got.Value != n.Value {
		t.Fatal("exported viewing key cannot read incoming notes")
	}
	// The viewing key contains no nullifier key: spending needs nk with OwnerTag(nk) == owner.
	if strings.Contains(bob.VK.Export(), hexOf(bob.SK.NullifierKey())) {
		t.Fatal("viewing key leaks the nullifier key")
	}
}

func hexOf(b [32]byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 64)
	for i, v := range b {
		out[2*i], out[2*i+1] = digits[v>>4], digits[v&15]
	}
	return string(out)
}

func TestTreePaths(t *testing.T) {
	var tr Tree
	empty := tr.Root()
	var cms [][32]byte
	for i := 0; i < 37; i++ {
		cms = append(cms, OwnerTag(digestFromBytes(bytes.Repeat([]byte{byte(i)}, 64))))
		tr.Append(cms[i])
	}
	if tr.Root() == empty {
		t.Fatal("root did not change")
	}
	for i, cm := range cms {
		p, err := tr.Path(uint64(i))
		if err != nil || p.Root(cm) != tr.Root() {
			t.Fatalf("path for leaf %d does not reach the root", i)
		}
		if p.Root(OwnerTag(digestFromBytes(bytes.Repeat([]byte{0xee}, 64)))) == tr.Root() {
			t.Fatal("path accepted a different leaf")
		}
	}
}

// settle closes epochs until nothing is queued.
func settle(p *Pool, epoch *uint64) []EpochResult {
	var out []EpochResult
	for range 10 {
		*epoch++
		r := p.CloseEpoch(*epoch)
		out = append(out, r)
		if !r.Held && p.Stats().Queued == 0 {
			break
		}
	}
	return out
}

func TestFullFlowDepositSendWithdraw(t *testing.T) {
	p := newPool(Config{MinBatch: 1, MaxHoldEpochs: 0, RootHistory: 100})
	alice, bob := wallet(t), wallet(t)
	var epoch uint64

	for _, amt := range []uint64{100 * Scale, 10 * Scale} {
		tx, err := alice.Deposit(amt)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Submit(tx); err != nil {
			t.Fatal(err)
		}
	}
	settle(p, &epoch)
	alice.Scan(p.Feed(0))
	if alice.Balance() != 110*Scale {
		t.Fatalf("alice balance %d", alice.Balance())
	}

	tx, err := alice.Send(bob.VK.Address(), 42*Scale, 1*Scale, p.PathAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(tx); err != nil {
		t.Fatal(err)
	}
	settle(p, &epoch)
	alice.Scan(p.Feed(alice.Scanned))
	bob.Scan(p.Feed(0))
	alice.Refresh(p.Spent)
	if bob.Balance() != 42*Scale {
		t.Fatalf("bob balance %d", bob.Balance())
	}
	if alice.Balance() != 110*Scale-42*Scale-1*Scale {
		t.Fatalf("alice balance after send %d", alice.Balance())
	}

	w, err := bob.Withdraw(10*Scale, "0x00000000000000000000000000000000000000b0", 0, p.PathAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(w); err != nil {
		t.Fatal(err)
	}
	res := settle(p, &epoch)
	last := res[len(res)-1]
	if len(last.Withdrawals) != 1 || last.Withdrawals[0].Amount != 10*Scale {
		t.Fatalf("withdrawal not paid: %+v", last)
	}
	if last.BundleID == "" {
		t.Fatal("epoch's new notes were not stored with RedTail-X")
	}
	bob.Scan(p.Feed(bob.Scanned))
	bob.Refresh(p.Spent)
	if bob.Balance() != 32*Scale {
		t.Fatalf("bob balance after withdraw %d", bob.Balance())
	}
}

func TestDoubleSpendAndBadValueRejected(t *testing.T) {
	p := newPool(Config{MinBatch: 1, MaxHoldEpochs: 0, RootHistory: 100})
	alice, bob := wallet(t), wallet(t)
	var epoch uint64
	d, _ := alice.Deposit(10 * Scale)
	p.Submit(d)
	settle(p, &epoch)
	alice.Scan(p.Feed(0))

	tx1, _ := alice.Send(bob.VK.Address(), 10*Scale, 0, p.PathAt)
	tx2, _ := alice.Send(bob.VK.Address(), 10*Scale, 0, p.PathAt) // same note again
	if err := p.Submit(tx1); err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(tx2); err == nil || !strings.Contains(err.Error(), "already spent") {
		t.Fatalf("double spend in the same epoch accepted: %v", err)
	}
	settle(p, &epoch)
	if err := p.Submit(tx2); err == nil {
		t.Fatal("double spend after settlement accepted")
	}

	bad, _ := alice.Deposit(10 * Scale)
	other, _ := alice.Deposit(10 * Scale)
	bad.Outputs[0] = other.Outputs[0] // swap in a note the proof was not made for
	if err := p.Submit(bad); err == nil {
		t.Fatal("output that the proof does not cover accepted")
	}
	odd, _ := alice.Deposit(10 * Scale)
	odd.PublicIn = 7 * Scale
	if err := p.Submit(odd); err == nil || !strings.Contains(err.Error(), "denomination") {
		t.Fatalf("non-denomination deposit accepted: %v", err)
	}
}

func TestStolenNoteCannotBeSpentWithoutNullifierKey(t *testing.T) {
	p := newPool(Config{MinBatch: 1, MaxHoldEpochs: 0, RootHistory: 100})
	alice, mallory := wallet(t), wallet(t)
	var epoch uint64
	d, _ := alice.Deposit(100 * Scale)
	p.Submit(d)
	settle(p, &epoch)
	alice.Scan(p.Feed(0))
	// Mallory learns everything about Alice's note except her nullifier key, and proves with her own.
	alice.SK, alice.Prover = mallory.SK, witnessProofs{}
	alice.Notes[0].NF = Nullifier(mallory.SK.NullifierKey(), alice.Notes[0].Note.Commitment(), alice.Notes[0].Position)
	tx, err := alice.Send(mallory.VK.Address(), 100*Scale, 0, p.PathAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(tx); err == nil {
		t.Fatal("note spent without its owner's nullifier key")
	}
}

func TestSmallBatchesAreHeldThenReleased(t *testing.T) {
	p := newPool(Config{MinBatch: 3, MaxHoldEpochs: 2, RootHistory: 100})
	alice := wallet(t)
	d, _ := alice.Deposit(1 * Scale)
	p.Submit(d)
	if r := p.CloseEpoch(1); !r.Held {
		t.Fatal("lone transaction settled immediately")
	}
	if r := p.CloseEpoch(2); !r.Held {
		t.Fatal("released before MaxHoldEpochs")
	}
	if r := p.CloseEpoch(3); r.Held || r.Applied != 1 {
		t.Fatalf("not released after MaxHoldEpochs: %+v", r)
	}
	for range 3 {
		d, _ := alice.Deposit(1 * Scale)
		p.Submit(d)
	}
	if r := p.CloseEpoch(4); r.Held || r.Applied != 3 {
		t.Fatalf("full batch not released at once: %+v", r)
	}
}

func TestSettlementOrderIsShuffled(t *testing.T) {
	// Over many epochs, the first deposit submitted must not always be the first note added.
	firstStaysFirst := 0
	for range 40 {
		p := newPool(Config{MinBatch: 1, MaxHoldEpochs: 0, RootHistory: 100})
		alice := wallet(t)
		var firstCM [32]byte
		for i := range 6 {
			d, _ := alice.Deposit(1 * Scale)
			if i == 0 {
				firstCM = d.Outputs[0].Commitment
			}
			p.Submit(d)
		}
		p.CloseEpoch(1)
		if p.Feed(0)[0].Commitment == firstCM {
			firstStaysFirst++
		}
	}
	if firstStaysFirst > 20 { // expected about 40/6 ≈ 7
		t.Fatalf("submission order leaks into settlement order (%d/40)", firstStaysFirst)
	}
}

func TestStatsOfEmptyPoolEncodeAsLists(t *testing.T) {
	b, err := json.Marshal(NewPool(DefaultConfig).Stats())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"last_epochs":null`) {
		t.Fatalf("empty pool encodes last_epochs as null: %s", b)
	}
}

func TestProofIsBoundToRecipient(t *testing.T) {
	p := newPool(Config{MinBatch: 1, MaxHoldEpochs: 0, RootHistory: 100})
	bob := wallet(t)
	var epoch uint64
	d, _ := bob.Deposit(10 * Scale)
	p.Submit(d)
	settle(p, &epoch)
	bob.Scan(p.Feed(0))
	w, err := bob.Withdraw(10*Scale, "0x00000000000000000000000000000000000000b0", 0, p.PathAt)
	if err != nil {
		t.Fatal(err)
	}
	w.Recipient = "0x00000000000000000000000000000000000000ee" // front-runner redirects the payout
	if err := p.Submit(w); err == nil {
		t.Fatal("proof accepted for a changed recipient")
	}
}

func TestRejectsTransactionsWithoutVerifier(t *testing.T) {
	p := NewPool(Config{MinBatch: 1, RootHistory: 100})
	d, _ := wallet(t).Deposit(1 * Scale)
	if err := p.Submit(d); err == nil {
		t.Fatal("pool without a verifier accepted a transaction")
	}
}

// TestHashesMatchCircuit checks the Go hashes against vectors from zk/spend-circuit.
func TestHashesMatchCircuit(t *testing.T) {
	b, err := os.ReadFile("testdata/spend_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Permutation struct {
			Input  [16]uint32 `json:"input"`
			Output [16]uint32 `json:"output"`
		} `json:"permutation"`
		NK             string   `json:"nk"`
		Rho            string   `json:"rho"`
		R              string   `json:"r"`
		Value          uint64   `json:"value"`
		OwnerTag       string   `json:"owner_tag"`
		NoteCommitment string   `json:"note_commitment"`
		Position       uint64   `json:"position"`
		Nullifier      string   `json:"nullifier"`
		Node           string   `json:"node"`
		Siblings       []string `json:"siblings"`
		MerkleRoot     string   `json:"merkle_root"`
		EmptyRoot      string   `json:"empty_root"`
		CacheTag       string   `json:"cache_tag"`
	}
	if err := json.Unmarshal(b, &v); err != nil || len(v.Siblings) != TreeDepth {
		t.Fatalf("bad vectors file: %v", err)
	}
	if permute(v.Permutation.Input) != v.Permutation.Output {
		t.Fatal("Poseidon2 permutation differs from the circuit's")
	}
	nk, rho, r := unhex(v.NK), unhex(v.Rho), unhex(v.R)
	owner := OwnerTag(nk)
	cm := noteCommitment(v.Value, owner, rho, r)
	path := Path{Position: v.Position}
	for l := range path.Siblings {
		path.Siblings[l] = unhex(v.Siblings[l])
	}
	var empty Tree
	for name, got := range map[string][2]string{
		"owner tag":       {hx(owner), v.OwnerTag},
		"note commitment": {hx(cm), v.NoteCommitment},
		"nullifier":       {hx(Nullifier(nk, cm, v.Position)), v.Nullifier},
		"tree node":       {hx(nodeHash(rho, r)), v.Node},
		"merkle root":     {hx(path.Root(cm)), v.MerkleRoot},
		"empty root":      {hx(empty.Root()), v.EmptyRoot},
		"cache tag":       {hx(CacheTag(nk)), v.CacheTag},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: Go %s, circuit %s", name, got[0], got[1])
		}
	}
}

// TestRealProofs runs deposit, send and withdraw with real Stwo proofs. It needs shard-spend:
// build zk/spend-circuit, or set SHARD_SPEND.
func TestRealProofs(t *testing.T) {
	tool, err := FindSpendTool()
	if err != nil {
		name := "shard-spend"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		local := filepath.Join("..", "..", "zk", "spend-circuit", "target", "release", name)
		if _, statErr := os.Stat(local); statErr != nil {
			t.Skip("shard-spend not built; skipping real-proof test")
		}
		tool = SpendTool{Path: local}
	}
	p := NewPool(Config{MinBatch: 1, RootHistory: 100, Verifier: tool,
		CacheTiers: DefaultCacheTiers, EpochsPerMonth: 1, CacheRewardPerEpoch: Scale / 10})
	alice, bob := walletWith(t, tool), walletWith(t, tool)
	var epoch uint64
	d, err := alice.Deposit(100 * Scale)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(d); err != nil {
		t.Fatal(err)
	}
	settle(p, &epoch)
	alice.Scan(p.Feed(0))
	tx, err := alice.Send(bob.VK.Address(), 60*Scale, Scale/2, p.PathAt)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("transfer proof: %d bytes of JSON", len(tx.Proof))
	if err := p.Submit(tx); err != nil {
		t.Fatal(err)
	}
	settle(p, &epoch)
	bob.Scan(p.Feed(0))
	w, err := bob.Withdraw(10*Scale, "0x00000000000000000000000000000000000000b0", 0, p.PathAt)
	if err != nil {
		t.Fatal(err)
	}
	stolen := w
	stolen.Recipient = "0x00000000000000000000000000000000000000ee"
	if err := p.Submit(stolen); err == nil {
		t.Fatal("real proof accepted for a changed recipient")
	}
	if err := p.Submit(w); err != nil {
		t.Fatal(err)
	}
	res := settle(p, &epoch)
	if last := res[len(res)-1]; len(last.Withdrawals) != 1 {
		t.Fatalf("withdrawal not paid: %+v", last)
	}
	bob.Scan(p.Feed(bob.Scanned))
	bob.Refresh(p.Spent)
	if bob.Balance() != 50*Scale {
		t.Fatalf("bob balance %d", bob.Balance())
	}

	// Lock 10 SHRD in a 3-month cache, let it mature, and claim it, all with real proofs.
	lock, err := bob.Lock(10*Scale, 3, 0, p.PathAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(lock); err != nil {
		t.Fatal(err)
	}
	settle(p, &epoch)
	for range 3 * p.cfg.EpochsPerMonth {
		epoch++
		p.CloseEpoch(epoch)
	}
	bob.Scan(p.Feed(bob.Scanned))
	bob.Refresh(p.Spent)
	mine := bob.FindCaches(p.Caches(0))
	if len(mine) != 1 || !mine[0].Matured || mine[0].Value <= 10*Scale {
		t.Fatalf("cache not found, not matured or did not grow: %+v", mine)
	}
	claim, err := bob.Claim(mine, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(claim); err != nil {
		t.Fatal(err)
	}
	settle(p, &epoch)
	bob.Scan(p.Feed(bob.Scanned))
	if bob.Balance() != 40*Scale+mine[0].Value {
		t.Fatalf("bob balance after claim %d, want %d", bob.Balance(), 40*Scale+mine[0].Value)
	}
}

func cachePool() *Pool {
	return newPool(Config{MinBatch: 1, RootHistory: 100, CacheTiers: DefaultCacheTiers,
		EpochsPerMonth: 1, CacheRewardPerEpoch: Scale})
}

// funded returns a wallet holding one note of each amount, settled in the pool.
func funded(t *testing.T, p *Pool, epoch *uint64, amounts ...uint64) *Wallet {
	t.Helper()
	w := wallet(t)
	for _, a := range amounts {
		d, err := w.Deposit(a)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Submit(d); err != nil {
			t.Fatal(err)
		}
	}
	settle(p, epoch)
	w.Scan(p.Feed(0))
	return w
}

func closeEpochs(p *Pool, epoch *uint64, n int) {
	for range n {
		*epoch++
		p.CloseEpoch(*epoch)
	}
}

func TestCacheLocksGrowsAndIsClaimed(t *testing.T) {
	p := cachePool()
	var epoch uint64
	alice := funded(t, p, &epoch, 100*Scale)
	lock, err := alice.Lock(10*Scale, 3, 0, p.PathAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(lock); err != nil {
		t.Fatal(err)
	}
	settle(p, &epoch)
	alice.Scan(p.Feed(alice.Scanned))
	alice.Refresh(p.Spent)
	if alice.Balance() != 90*Scale {
		t.Fatalf("balance after lock %d", alice.Balance())
	}
	mine := alice.FindCaches(p.Caches(0))
	if len(mine) != 1 || mine[0].Amount != 10*Scale || mine[0].Matured {
		t.Fatalf("cache: %+v", mine)
	}
	// Too early: the cache is still locked.
	if early, err := alice.Claim([]OwnedCache{{Cache: Cache{ID: 0, Tag: mine[0].Tag, Matured: true, Value: mine[0].Value}, CK: mine[0].CK}}, 0); err == nil {
		if p.Submit(early) == nil {
			t.Fatal("cache claimed before its unlock epoch")
		}
	}
	closeEpochs(p, &epoch, 3)
	mine = alice.FindCaches(p.Caches(0))
	if !mine[0].Matured || mine[0].Value <= 10*Scale {
		t.Fatalf("cache did not mature or grow: %+v", mine[0])
	}
	// Mallory sees the public record and tries to claim it with her own key.
	mallory := wallet(t)
	theft, err := mallory.Claim([]OwnedCache{{Cache: mine[0].Cache, CK: mallory.SK.CacheKey(mine[0].LockNullifier)}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if p.Submit(theft) == nil {
		t.Fatal("cache claimed without its key")
	}
	claim, err := alice.Claim(mine, Scale/10)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(claim); err != nil {
		t.Fatal(err)
	}
	again, _ := alice.Claim(mine, 0)
	if p.Submit(again) == nil {
		t.Fatal("the same cache claimed twice while the first claim was queued")
	}
	settle(p, &epoch)
	alice.Scan(p.Feed(alice.Scanned))
	if want := 90*Scale + mine[0].Value - Scale/10; alice.Balance() != want {
		t.Fatalf("balance after claim %d, want %d", alice.Balance(), want)
	}
	if p.Submit(again) == nil {
		t.Fatal("the same cache claimed twice")
	}
}

func TestLongerCachesGrowFaster(t *testing.T) {
	p := cachePool()
	var epoch uint64
	alice := funded(t, p, &epoch, 10*Scale)
	bob := funded(t, p, &epoch, 10*Scale)
	bob.Scan(p.Feed(0))
	// Both caches settle in the same epoch, so they earn over exactly the same epochs.
	for _, l := range []struct {
		w      *Wallet
		months int
	}{{alice, 3}, {bob, 14}} {
		lock, err := l.w.Lock(10*Scale, l.months, 0, p.PathAt)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Submit(lock); err != nil {
			t.Fatal(err)
		}
	}
	settle(p, &epoch)
	closeEpochs(p, &epoch, 2)
	c := p.Caches(0)
	short, long := c[0].Value-c[0].Amount, c[1].Value-c[1].Amount
	if c[0].Months != 3 {
		short, long = long, short
	}
	if ratio := float64(long) / float64(short); ratio < 1.6 || ratio > 1.9 {
		t.Fatalf("14-month cache earned %.2fx the 3-month one, want about 1.75x", ratio)
	}
}

func TestLocksAreDenominationsWithoutRecipient(t *testing.T) {
	p := cachePool()
	var epoch uint64
	alice := funded(t, p, &epoch, 100*Scale)
	if _, err := alice.Lock(7*Scale, 3, 0, p.PathAt); err == nil {
		t.Fatal("non-denomination lock built")
	}
	lock, _ := alice.Lock(10*Scale, 5, 0, p.PathAt)
	if p.Submit(lock) == nil {
		t.Fatal("lock with no such tier accepted")
	}
}

// Audit finding: a caller that keeps a reference to a submitted transaction must not be able to
// change what settles after the proof was verified.
func TestQueuedTransactionCannotBeChangedAfterVerification(t *testing.T) {
	p := newPool(Config{MinBatch: 1, RootHistory: 100})
	alice := wallet(t)
	d, err := alice.Deposit(10 * Scale)
	if err != nil {
		t.Fatal(err)
	}
	original := d.Outputs[0].Commitment
	if err := p.Submit(d); err != nil {
		t.Fatal(err)
	}
	d.Outputs[0].Commitment = [32]byte{1, 2, 3} // mutate the caller's copy after Submit
	d.Outputs[0].Ciphertext.Box[0] ^= 0xff
	r := p.CloseEpoch(1)
	feed := p.Feed(0)
	if r.Applied != 1 || len(feed) != 1 || feed[0].Commitment != original {
		t.Fatalf("settled a changed transaction: applied %d, feed %+v", r.Applied, feed)
	}
	if _, err := alice.VK.Decrypt(feed[0].Ciphertext, original); err != nil {
		t.Fatal("the queued ciphertext was changed after Submit")
	}
}

// Audit finding: closing the same epoch twice must not pay cache rewards twice.
func TestEpochClosesOnlyOnce(t *testing.T) {
	p := cachePool()
	var epoch uint64
	alice := funded(t, p, &epoch, 10*Scale)
	lock, err := alice.Lock(10*Scale, 3, 0, p.PathAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(lock); err != nil {
		t.Fatal(err)
	}
	settle(p, &epoch)
	epoch++
	p.CloseEpoch(epoch)
	once := p.Caches(0)[0].Value
	p.CloseEpoch(epoch)     // the same epoch again
	p.CloseEpoch(epoch - 1) // and an older one
	if again := p.Caches(0)[0].Value; again != once {
		t.Fatalf("re-closing an epoch changed the cache from %d to %d", once, again)
	}
}

// Audit finding: a withdrawal recipient must be a real EVM address, not just 42 characters.
func TestWithdrawalNeedsAValidAddress(t *testing.T) {
	p := newPool(Config{MinBatch: 1, RootHistory: 100})
	bob := wallet(t)
	var epoch uint64
	d, _ := bob.Deposit(10 * Scale)
	p.Submit(d)
	settle(p, &epoch)
	bob.Scan(p.Feed(0))
	for _, bad := range []string{"0xZZ000000000000000000000000000000000000b0", "not-an-address-but-exactly-42-characters!!"} {
		w, err := bob.Withdraw(10*Scale, bad, 0, p.PathAt)
		if err != nil {
			t.Fatal(err)
		}
		if p.Submit(w) == nil {
			t.Fatalf("withdrawal to %q accepted", bad)
		}
	}
}
