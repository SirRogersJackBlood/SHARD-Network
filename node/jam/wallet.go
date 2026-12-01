package jam

import (
	"errors"
	"slices"
)

// Wallet holds a spending key and the notes found for it.
type Wallet struct {
	SK      SpendingKey
	VK      *ViewingKey
	Notes   []OwnedNote
	Scanned uint64 // feed position scanned up to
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
			w.Notes = append(w.Notes, OwnedNote{Note: n, Position: e.Position, NF: Nullifier(nk, e.Commitment)})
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

func output(value uint64, to Address) (Output, error) {
	n, err := NewNote(value, to.Owner)
	if err != nil {
		return Output{}, err
	}
	ct, err := Encrypt(n, to)
	return Output{Commitment: n.Commitment(), Ciphertext: ct, Opening: &n}, err
}

// Deposit builds a transaction that moves one denomination from public funds into a new note.
func (w *Wallet) Deposit(amount uint64) (Tx, error) {
	if !isDenomination(amount) {
		return Tx{}, errors.New("deposit must be 1, 10, 100 or 1000 SHRD")
	}
	o, err := output(amount, w.VK.Address())
	return Tx{PublicIn: amount, Outputs: []Output{o}}, err
}

// pathFn fetches a membership path and the root it leads to.
type pathFn func(pos uint64) (Path, [32]byte, error)

// spend selects unspent notes covering amount+fee and returns inputs, change and anchor.
func (w *Wallet) spend(amount, fee uint64, paths pathFn) ([]Input, uint64, [32]byte, error) {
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
		return nil, 0, [32]byte{}, errors.New("not enough unspent balance")
	}
	if len(picked) > 4 {
		return nil, 0, [32]byte{}, errors.New("needs more than 4 notes; consolidate first")
	}
	nk := w.SK.NullifierKey()
	var anchor [32]byte
	var inputs []Input
	for _, n := range picked {
		p, root, err := paths(n.Position)
		if err != nil {
			return nil, 0, anchor, err
		}
		anchor = root
		inputs = append(inputs, Input{Nullifier: n.NF, Witness: &Witness{Note: n.Note, NK: nk, Path: p}})
	}
	// All paths must lead to the same anchor; refetching after the last call keeps them consistent.
	for i := range inputs {
		p, root, err := paths(inputs[i].Witness.Path.Position)
		if err != nil || root != anchor {
			return nil, 0, anchor, errors.New("tree changed while building; try again")
		}
		inputs[i].Witness.Path = p
	}
	return inputs, total - need, anchor, nil
}

// Send builds a private transfer of amount to an address.
func (w *Wallet) Send(to Address, amount, fee uint64, paths pathFn) (Tx, error) {
	inputs, change, anchor, err := w.spend(amount, fee, paths)
	if err != nil {
		return Tx{}, err
	}
	o, err := output(amount, to)
	if err != nil {
		return Tx{}, err
	}
	tx := Tx{Anchor: anchor, Inputs: inputs, Outputs: []Output{o}, Fee: fee}
	if change > 0 {
		c, err := output(change, w.VK.Address())
		if err != nil {
			return Tx{}, err
		}
		tx.Outputs = append(tx.Outputs, c)
	}
	return tx, nil
}

// Withdraw builds a withdrawal of one denomination to a public EVM address.
func (w *Wallet) Withdraw(amount uint64, recipient string, fee uint64, paths pathFn) (Tx, error) {
	if !isDenomination(amount) {
		return Tx{}, errors.New("withdrawal must be 1, 10, 100 or 1000 SHRD")
	}
	inputs, change, anchor, err := w.spend(amount, fee, paths)
	if err != nil {
		return Tx{}, err
	}
	tx := Tx{Anchor: anchor, Inputs: inputs, PublicOut: amount, Recipient: recipient, Fee: fee}
	if change > 0 {
		c, err := output(change, w.VK.Address())
		if err != nil {
			return Tx{}, err
		}
		tx.Outputs = append(tx.Outputs, c)
	}
	return tx, nil
}
