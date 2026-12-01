package jam

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"sync"

	"shard/node/redtailx"
)

// Scale is the number of Jam units per SHRD. The devnet counts in nano-SHRD so every amount fits
// in a uint64; the chain itself uses 18-decimal base units (docs/token.md).
const Scale = 1_000_000_000 // units per SHRD inside Jam (nano-SHRD)

// Denominations are the only amounts that may cross the pool boundary, so deposits and
// withdrawals of the same size look alike: 1, 10, 100 and 1,000 SHRD.
var Denominations = []uint64{1 * Scale, 10 * Scale, 100 * Scale, 1000 * Scale}

// Input is one note being spent. Witness is the DEVNET STAND-IN: in the real design it is
// replaced by a Stwo proof, and only the nullifier and anchor are public.
type Input struct {
	Nullifier [32]byte `json:"nullifier"`
	Witness   *Witness `json:"witness"`
}

// Witness is what the zero-knowledge spend proof will hide.
type Witness struct {
	Note Note     `json:"note"`
	NK   [32]byte `json:"nk"`
	Path Path     `json:"path"`
}

// Output is one new note: its commitment, its ciphertext for the recipient, and (devnet stand-in)
// its opening so the verifier can check value balance without a proof.
type Output struct {
	Commitment [32]byte   `json:"commitment"`
	Ciphertext Ciphertext `json:"ciphertext"`
	Opening    *Note      `json:"opening"`
}

// Tx is a deposit (PublicIn > 0, no inputs), a transfer, or a withdrawal (PublicOut > 0).
type Tx struct {
	Anchor    [32]byte `json:"anchor"` // a recent tree root the inputs' paths lead to
	Inputs    []Input  `json:"inputs"`
	Outputs   []Output `json:"outputs"`
	PublicIn  uint64   `json:"public_in"`
	PublicOut uint64   `json:"public_out"`
	Recipient string   `json:"recipient,omitempty"` // EVM address for withdrawals
	Fee       uint64   `json:"fee"`
}

// Config controls batching.
type Config struct {
	MinBatch      int // hold the queue until at least this many transactions are waiting...
	MaxHoldEpochs int // ...but never longer than this
	RootHistory   int // how many recent roots are accepted as anchors
}

// DefaultConfig is used by the devnet.
var DefaultConfig = Config{MinBatch: 4, MaxHoldEpochs: 3, RootHistory: 100}

// Pool is the shielded pool's state machine.
type Pool struct {
	mu         sync.Mutex
	cfg        Config
	tree       Tree
	roots      [][32]byte
	nullifiers map[[32]byte]bool
	nfFeed     [][32]byte // every published nullifier, in order, so wallets check spends locally
	queue      []Tx
	held       int
	feed       []FeedEntry
	epochs     []EpochResult
	withdrawn  map[string]uint64
}

// FeedEntry is a published note: wallets scan these to find their own.
type FeedEntry struct {
	Position   uint64     `json:"position"`
	Commitment [32]byte   `json:"commitment"`
	Ciphertext Ciphertext `json:"ciphertext"`
	Epoch      uint64     `json:"epoch"`
}

// Withdrawal is value leaving the pool, paid at the end of the epoch.
type Withdrawal struct {
	Recipient string `json:"recipient"`
	Amount    uint64 `json:"amount"`
}

// EpochResult records what one epoch close did.
type EpochResult struct {
	Epoch       uint64       `json:"epoch"`
	Held        bool         `json:"held"`
	Applied     int          `json:"applied"`
	Rejected    []string     `json:"rejected,omitempty"`
	Withdrawals []Withdrawal `json:"withdrawals,omitempty"`
	Root        [32]byte     `json:"root"`
	NotesAdded  int          `json:"notes_added"`
	BundleID    string       `json:"bundle_manifest_id,omitempty"` // RedTail-X manifest of the epoch's new notes
}

// NewPool returns an empty pool.
func NewPool(cfg Config) *Pool {
	p := &Pool{cfg: cfg, nullifiers: map[[32]byte]bool{}, withdrawn: map[string]uint64{}}
	p.roots = append(p.roots, p.tree.Root())
	return p
}

func isDenomination(v uint64) bool { return slices.Contains(Denominations, v) }

// check validates a transaction against the current state. Called with p.mu held.
func (p *Pool) check(tx *Tx, pending map[[32]byte]bool) error {
	if tx.PublicIn > 0 && tx.PublicOut > 0 {
		return errors.New("a transaction cannot both deposit and withdraw")
	}
	if tx.PublicIn > 0 && (!isDenomination(tx.PublicIn) || len(tx.Inputs) > 0) {
		return errors.New("deposits must be exactly one denomination (1, 10, 100 or 1000 SHRD) and spend no notes")
	}
	if tx.PublicOut > 0 && !isDenomination(tx.PublicOut) {
		return errors.New("withdrawals must be exactly one denomination (1, 10, 100 or 1000 SHRD)")
	}
	if tx.PublicOut > 0 && len(tx.Recipient) != 42 {
		return errors.New("withdrawals need an EVM recipient address")
	}
	if len(tx.Inputs) > 4 || len(tx.Outputs) > 4 || len(tx.Outputs) == 0 && tx.PublicOut == 0 {
		return errors.New("1 to 4 outputs and at most 4 inputs")
	}
	if len(tx.Inputs) > 0 && !slices.Contains(p.roots, tx.Anchor) {
		return errors.New("anchor is not a recent tree root")
	}
	in := new(big.Int).SetUint64(tx.PublicIn)
	out := new(big.Int).SetUint64(tx.PublicOut + tx.Fee)
	seen := map[[32]byte]bool{}
	for _, i := range tx.Inputs {
		if p.nullifiers[i.Nullifier] || pending[i.Nullifier] || seen[i.Nullifier] {
			return errors.New("note already spent")
		}
		seen[i.Nullifier] = true
		w := i.Witness
		if w == nil {
			return errors.New("missing spend witness (devnet stand-in for the ZK proof)")
		}
		cm := w.Note.Commitment()
		if OwnerTag(w.NK) != w.Note.Owner || Nullifier(w.NK, cm) != i.Nullifier || w.Path.Root(cm) != tx.Anchor {
			return errors.New("spend witness does not check out")
		}
		in.Add(in, new(big.Int).SetUint64(w.Note.Value))
	}
	for _, o := range tx.Outputs {
		if o.Opening == nil || o.Opening.Commitment() != o.Commitment {
			return errors.New("output opening does not match its commitment")
		}
		out.Add(out, new(big.Int).SetUint64(o.Opening.Value))
	}
	if in.Cmp(out) != 0 {
		return fmt.Errorf("value does not balance: in %s, out %s", in, out)
	}
	return nil
}

// Submit validates a transaction and queues it for the end of the epoch.
func (p *Pool) Submit(tx Tx) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	pending := map[[32]byte]bool{}
	for _, q := range p.queue {
		for _, i := range q.Inputs {
			pending[i.Nullifier] = true
		}
	}
	if err := p.check(&tx, pending); err != nil {
		return err
	}
	p.queue = append(p.queue, tx)
	return nil
}

// CloseEpoch settles the queue in a random order. Small queues are held for up to
// MaxHoldEpochs so a lone transaction is not settled on its own.
func (p *Pool) CloseEpoch(epoch uint64) EpochResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	res := EpochResult{Epoch: epoch}
	if len(p.queue) == 0 { // nothing to settle: not worth a history entry or a new anchor
		res.Root = p.tree.Root()
		return res
	}
	if len(p.queue) < p.cfg.MinBatch && p.held < p.cfg.MaxHoldEpochs {
		p.held++
		res.Held, res.Root = true, p.tree.Root()
		p.epochs = append(p.epochs, res)
		return res
	}
	p.held = 0
	queue := p.queue
	p.queue = nil
	shuffle(queue)
	var added []FeedEntry
	for _, tx := range queue {
		if err := p.check(&tx, nil); err != nil {
			res.Rejected = append(res.Rejected, err.Error())
			continue
		}
		for _, i := range tx.Inputs {
			p.nullifiers[i.Nullifier] = true
			p.nfFeed = append(p.nfFeed, i.Nullifier)
		}
		for _, o := range tx.Outputs {
			pos := p.tree.Append(o.Commitment)
			added = append(added, FeedEntry{Position: pos, Commitment: o.Commitment, Ciphertext: o.Ciphertext, Epoch: epoch})
		}
		if tx.PublicOut > 0 {
			res.Withdrawals = append(res.Withdrawals, Withdrawal{Recipient: tx.Recipient, Amount: tx.PublicOut})
			p.withdrawn[tx.Recipient] += tx.PublicOut
		}
		res.Applied++
	}
	p.feed = append(p.feed, added...)
	res.Root, res.NotesAdded = p.tree.Root(), len(added)
	p.roots = append(p.roots, res.Root)
	if len(p.roots) > p.cfg.RootHistory {
		p.roots = p.roots[len(p.roots)-p.cfg.RootHistory:]
	}
	if len(added) > 0 { // keep the epoch's new notes available even if storage nodes go offline
		bundle, _ := json.Marshal(added)
		_, m := redtailx.Encode(bundle)
		id := m.ID()
		res.BundleID = fmt.Sprintf("%x", id[:])
	}
	p.epochs = append(p.epochs, res)
	return res
}

func shuffle(txs []Tx) {
	for i := len(txs) - 1; i > 0; i-- {
		j, _ := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		txs[i], txs[j.Int64()] = txs[j.Int64()], txs[i]
	}
}

// Feed returns published notes from position `from` on.
func (p *Pool) Feed(from uint64) []FeedEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	if from >= uint64(len(p.feed)) {
		return nil
	}
	return slices.Clone(p.feed[from:])
}

// Nullifiers returns published nullifiers from index `from` on. Wallets download all of them
// rather than asking about their own, which would reveal which notes they hold.
func (p *Pool) Nullifiers(from int) [][32]byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	if from >= len(p.nfFeed) {
		return nil
	}
	return slices.Clone(p.nfFeed[from:])
}

// Spent reports whether a nullifier has been published.
func (p *Pool) Spent(nf [32]byte) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.nullifiers[nf]
}

// PathAt returns the membership path for a note and the current root.
func (p *Pool) PathAt(pos uint64) (Path, [32]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	path, err := p.tree.Path(pos)
	return path, p.tree.Root(), err
}

// Stats are the public numbers the app shows.
type Stats struct {
	Notes         uint64        `json:"notes"` // anonymity set: every note ever created
	Spent         int           `json:"spent"`
	Queued        int           `json:"queued"`
	HeldEpochs    int           `json:"held_epochs"`
	MinBatch      int           `json:"min_batch"`
	Denominations []uint64      `json:"denominations"`
	Root          string        `json:"root"`
	LastEpochs    []EpochResult `json:"last_epochs"`
}

// Stats returns the pool's public figures.
func (p *Pool) Stats() Stats {
	p.mu.Lock()
	defer p.mu.Unlock()
	last := append([]EpochResult{}, p.epochs...) // never nil: clients expect a list
	if len(last) > 5 {
		last = last[len(last)-5:]
	}
	r := p.tree.Root()
	return Stats{Notes: p.tree.Size(), Spent: len(p.nullifiers), Queued: len(p.queue), HeldEpochs: p.held,
		MinBatch: p.cfg.MinBatch, Denominations: Denominations, Root: fmt.Sprintf("%x", r[:]), LastEpochs: last}
}
