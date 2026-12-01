package jam

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func wallet(t *testing.T) *Wallet {
	t.Helper()
	sk, err := NewSpendingKey()
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWallet(sk)
	if err != nil {
		t.Fatal(err)
	}
	return w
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
		cms = append(cms, hash32("leaf", []byte{byte(i)}))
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
		if p.Root(hash32("other")) == tr.Root() {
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
	p := NewPool(Config{MinBatch: 1, MaxHoldEpochs: 0, RootHistory: 100})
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
	p := NewPool(Config{MinBatch: 1, MaxHoldEpochs: 0, RootHistory: 100})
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
	bad.Outputs[0].Opening.Value = 11 * Scale // claims more than deposited
	if err := p.Submit(bad); err == nil {
		t.Fatal("output opening that does not match its commitment accepted")
	}
	odd, _ := alice.Deposit(10 * Scale)
	odd.PublicIn = 7 * Scale
	if err := p.Submit(odd); err == nil || !strings.Contains(err.Error(), "denomination") {
		t.Fatalf("non-denomination deposit accepted: %v", err)
	}
}

func TestStolenNoteCannotBeSpentWithoutNullifierKey(t *testing.T) {
	p := NewPool(Config{MinBatch: 1, MaxHoldEpochs: 0, RootHistory: 100})
	alice, mallory := wallet(t), wallet(t)
	var epoch uint64
	d, _ := alice.Deposit(100 * Scale)
	p.Submit(d)
	settle(p, &epoch)
	alice.Scan(p.Feed(0))
	tx, _ := alice.Send(mallory.VK.Address(), 100*Scale, 0, p.PathAt)
	tx.Inputs[0].Witness.NK = mallory.SK.NullifierKey() // try to spend with the wrong key
	tx.Inputs[0].Nullifier = Nullifier(tx.Inputs[0].Witness.NK, tx.Inputs[0].Witness.Note.Commitment())
	if err := p.Submit(tx); err == nil {
		t.Fatal("note spent without its owner's nullifier key")
	}
}

func TestSmallBatchesAreHeldThenReleased(t *testing.T) {
	p := NewPool(Config{MinBatch: 3, MaxHoldEpochs: 2, RootHistory: 100})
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
		p := NewPool(Config{MinBatch: 1, MaxHoldEpochs: 0, RootHistory: 100})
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
