package blackfrost

import (
	"errors"
	"fmt"
	"slices"
)

// Wallet holds a spending key and the notes found for it.
type Wallet struct {
	SK      SpendingKey
	VK      *ViewingKey
	Notes   []OwnedNote
	Scanned uint64 // feed position scanned up to
	// Prover makes the proof every transaction needs. It sees the nullifier key, so it must
	// run on the same machine as the wallet.
	Prover Prover `json:"-"`
}

// OwnedNote is a note found by scanning, with where it sits in the tree.
type OwnedNote struct {
	Note     Note     `json:"note"`
	Position uint64   `json:"position"`
	Spent    bool     `json:"spent"`
	NF       [32]byte `json:"nullifier"`
}

// NewWallet creates a wallet for sk.
func NewWallet(sk SpendingKey) (*Wallet, error) {
	vk, err := sk.ViewingKey()
	if err != nil {
		return nil, err
	}
	return &Wallet{SK: sk, VK: vk}, nil
}

// Scan reads new feed entries and keeps the ones addressed to this wallet.
func (w *Wallet) Scan(entries []FeedEntry) int {
	found := 0
	nk := w.SK.NullifierKey()
	for _, e := range entries {
		if e.Position < w.Scanned {
			continue
		}
		if n, err := w.VK.Decrypt(e.Ciphertext, e.Commitment); err == nil {
			w.Notes = append(w.Notes, OwnedNote{Note: n, Position: e.Position, NF: Nullifier(nk, e.Commitment, e.Position)})
			found++
		}
		w.Scanned = e.Position + 1
	}
	return found
}

// Refresh marks notes whose nullifiers have been published.
func (w *Wallet) Refresh(spent func([32]byte) bool) {
	for i := range w.Notes {
		if !w.Notes[i].Spent && spent(w.Notes[i].NF) {
			w.Notes[i].Spent = true
		}
	}
}

// Balance is the sum of unspent notes.
func (w *Wallet) Balance() uint64 {
	var b uint64
	for _, n := range w.Notes {
		if !n.Spent {
			b += n.Note.Value
		}
	}
	return b
}

// pending is a transaction being built, with the openings the proof needs.
type pending struct {
	tx      Tx
	spends  []SpendWitness
	outputs []OutputWitness
	claims  []ClaimWitness
}

func (b *pending) addOutput(value uint64, to Address) error {
	n, err := NewNote(value, to.Owner)
	if err != nil {
		return err
	}
	ct, err := Encrypt(n, to)
	if err != nil {
		return err
	}
	b.tx.Outputs = append(b.tx.Outputs, Output{Commitment: n.Commitment(), Ciphertext: ct})
	b.outputs = append(b.outputs, OutputWitness{Value: n.Value, Owner: hx(n.Owner), Rho: hx(n.Rho), R: hx(n.R)})
	return nil
}

// finish proves the transaction. The proof binds every other field, so nothing may change after.
func (w *Wallet) finish(b *pending) (Tx, error) {
	if w.Prover == nil {
		return Tx{}, errors.New("wallet has no prover")
	}
	req := ProveRequest{Statement: b.tx.Statement(), Spends: b.spends, Outputs: b.outputs, Claims: b.claims}
	if req.Claims == nil {
		req.Claims = []ClaimWitness{}
	}
	if req.Spends == nil {
		req.Spends = []SpendWitness{}
	}
	if req.Outputs == nil {
		req.Outputs = []OutputWitness{}
	}
	proof, err := w.Prover.Prove(req)
	if err != nil {
		return Tx{}, err
	}
	b.tx.Proof = proof
	return b.tx, nil
}

// Deposit builds a transaction that moves one denomination from public funds into a new note.
func (w *Wallet) Deposit(amount uint64) (Tx, error) {
	if !isDenomination(amount) {
		return Tx{}, errors.New("deposit must be 1, 10, 100 or 1000 SHRD")
	}
	b := &pending{tx: Tx{PublicIn: amount}}
	if err := b.addOutput(amount, w.VK.Address()); err != nil {
		return Tx{}, err
	}
	return w.finish(b)
}

// pathFn fetches a membership path and the root it leads to.
type pathFn func(pos uint64) (Path, [32]byte, error)

// spend selects unspent notes covering amount+fee, adds them as inputs and returns the change.
func (w *Wallet) spend(b *pending, amount, fee uint64, paths pathFn) (uint64, error) {
	need := amount + fee
	var picked []OwnedNote
	var total uint64
	notes := slices.Clone(w.Notes)
	slices.SortFunc(notes, func(a, b OwnedNote) int { // largest first: fewest inputs
		if a.Note.Value > b.Note.Value {
			return -1
		}
		if a.Note.Value < b.Note.Value {
			return 1
		}
		return 0
	})
	for _, n := range notes {
		if n.Spent || total >= need {
			continue
		}
		picked = append(picked, n)
		total += n.Note.Value
	}
	if total < need {
		return 0, errors.New("not enough unspent balance")
	}
	if len(picked) > 4 {
		return 0, errors.New("needs more than 4 notes; consolidate first")
	}
	nk := w.SK.NullifierKey()
	var anchor [32]byte
	var got []Path
	for i, n := range picked {
		p, root, err := paths(n.Position)
		if err != nil {
			return 0, err
		}
		if i > 0 && root != anchor {
			return 0, errors.New("tree changed while building; try again")
		}
		anchor = root
		got = append(got, p)
	}
	b.tx.Anchor = anchor
	for i, n := range picked {
		sib := make([]string, TreeDepth)
		for l, s := range got[i].Siblings {
			sib[l] = hx(s)
		}
		b.tx.Inputs = append(b.tx.Inputs, Input{Nullifier: n.NF})
		b.spends = append(b.spends, SpendWitness{
			NK: hx(nk), Value: n.Note.Value, Rho: hx(n.Note.Rho), R: hx(n.Note.R),
			Position: n.Position, Siblings: sib,
		})
	}
	return total - need, nil
}

// Send builds a private transfer of amount to an address.
func (w *Wallet) Send(to Address, amount, fee uint64, paths pathFn) (Tx, error) {
	b := &pending{tx: Tx{Fee: fee}}
	change, err := w.spend(b, amount, fee, paths)
	if err != nil {
		return Tx{}, err
	}
	if err := b.addOutput(amount, to); err != nil {
		return Tx{}, err
	}
	if change > 0 {
		if err := b.addOutput(change, w.VK.Address()); err != nil {
			return Tx{}, err
		}
	}
	return w.finish(b)
}

// Withdraw builds a withdrawal of one denomination to a public EVM address.
func (w *Wallet) Withdraw(amount uint64, recipient string, fee uint64, paths pathFn) (Tx, error) {
	if !isDenomination(amount) {
		return Tx{}, errors.New("withdrawal must be 1, 10, 100 or 1000 SHRD")
	}
	b := &pending{tx: Tx{PublicOut: amount, Recipient: recipient, Fee: fee}}
	change, err := w.spend(b, amount, fee, paths)
	if err != nil {
		return Tx{}, err
	}
	if change > 0 {
		if err := b.addOutput(change, w.VK.Address()); err != nil {
			return Tx{}, err
		}
	}
	return w.finish(b)
}

// Lock builds a transaction that moves one denomination from this wallet's notes into a cache
// locked for the given number of months.
func (w *Wallet) Lock(amount uint64, months int, fee uint64, paths pathFn) (Tx, error) {
	if !isDenomination(amount) {
		return Tx{}, errors.New("a cache holds exactly 1, 10, 100 or 1000 SHRD")
	}
	b := &pending{tx: Tx{PublicOut: amount, Fee: fee}}
	change, err := w.spend(b, amount, fee, paths)
	if err != nil {
		return Tx{}, err
	}
	// The cache key comes from the first nullifier, so the wallet can always find it again.
	ck := w.SK.CacheKey(b.tx.Inputs[0].Nullifier)
	b.tx.Lock = &LockRequest{Months: months, Tag: CacheTag(ck)}
	if change > 0 {
		if err := b.addOutput(change, w.VK.Address()); err != nil {
			return Tx{}, err
		}
	}
	return w.finish(b)
}

// OwnedCache is a cache this wallet can claim.
type OwnedCache struct {
	Cache
	CK [32]byte `json:"-"`
}

// FindCaches picks this wallet's caches out of the public list: each one's lock nullifier is a
// nullifier of a note this wallet spent, and its tag matches the key derived from it.
func (w *Wallet) FindCaches(all []Cache) []OwnedCache {
	mine := map[[32]byte]bool{}
	for _, n := range w.Notes {
		mine[n.NF] = true
	}
	var out []OwnedCache
	for _, c := range all {
		if !mine[c.LockNullifier] {
			continue
		}
		if ck := w.SK.CacheKey(c.LockNullifier); CacheTag(ck) == c.Tag {
			out = append(out, OwnedCache{Cache: c, CK: ck})
		}
	}
	return out
}

// Claim builds a transaction that moves matured caches (up to 4) into one new private note.
func (w *Wallet) Claim(caches []OwnedCache, fee uint64) (Tx, error) {
	if len(caches) == 0 || len(caches) > 4 {
		return Tx{}, errors.New("claim 1 to 4 caches at a time")
	}
	b := &pending{tx: Tx{Fee: fee}}
	var total uint64
	for _, c := range caches {
		if !c.Matured || c.Claimed {
			return Tx{}, fmt.Errorf("cache %d is not ready to claim", c.ID)
		}
		total += c.Value
		b.tx.Claims = append(b.tx.Claims, ClaimRequest{Cache: c.ID, Tag: c.Tag})
		b.claims = append(b.claims, ClaimWitness{CK: hx(c.CK)})
	}
	if fee >= total {
		return Tx{}, errors.New("fee is larger than the caches' value")
	}
	b.tx.PublicIn = total
	if err := b.addOutput(total-fee, w.VK.Address()); err != nil {
		return Tx{}, err
	}
	return w.finish(b)
}
