package devnet

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// NodeRecord is everything the devnet verifier remembers about an enrolled node.
type NodeRecord struct {
	ID            string    `json:"id"`
	Operator      string    `json:"operator"`
	Name          string    `json:"name,omitempty"`
	EKFingerprint string    `json:"ek_fingerprint"`
	AKPublic      []byte    `json:"ak_public"`
	IdentityPK    []byte    `json:"identity_pk"`
	VendorID      string    `json:"vendor_id"`
	Vendor        string    `json:"vendor"`
	Kind          string    `json:"kind"`
	Firmware      string    `json:"firmware"`
	TPMFail       bool      `json:"tpm_fail"`
	EnrolledEpoch uint64    `json:"enrolled_epoch"`
	EnrolledAt    time.Time `json:"enrolled_at"`
	Quotes        []uint64  `json:"quotes"` // epochs with an accepted quote, ascending
	LastQuoteAt   time.Time `json:"last_quote_at"`
	Tier          string    `json:"tier"`
	Events        []Event   `json:"events"`
}

// Event is a recorded change; missed quotes are derived, not stored.
type Event struct {
	Epoch  uint64    `json:"epoch"`
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail"`
}

// State is persisted to disk after every change.
type State struct {
	Secret  string                 `json:"secret"`  // hex; derives epoch nonces
	Genesis time.Time              `json:"genesis"` // epoch 0 starts here
	Nodes   map[string]*NodeRecord `json:"nodes"`
	EKs     map[string]string      `json:"eks"` // EK fingerprint -> node ID
}

const maxQuotesKept = 50_000

func loadState(path string) (*State, error) {
	s := &State{Nodes: map[string]*NodeRecord{}, EKs: map[string]string{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		secret := make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return nil, err
		}
		s.Secret = hex.EncodeToString(secret)
		s.Genesis = time.Now().UTC().Truncate(time.Second)
		return s, saveState(path, s)
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	if s.Nodes == nil {
		s.Nodes = map[string]*NodeRecord{}
	}
	if s.EKs == nil {
		s.EKs = map[string]string{}
	}
	return s, nil
}

func saveState(path string, s *State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// recordQuote adds an epoch to the sorted list once. It reports whether it was new.
func (n *NodeRecord) recordQuote(epoch uint64) bool {
	i := sort.Search(len(n.Quotes), func(i int) bool { return n.Quotes[i] >= epoch })
	if i < len(n.Quotes) && n.Quotes[i] == epoch {
		return false
	}
	n.Quotes = append(n.Quotes, 0)
	copy(n.Quotes[i+1:], n.Quotes[i:])
	n.Quotes[i] = epoch
	if len(n.Quotes) > maxQuotesKept {
		n.Quotes = n.Quotes[len(n.Quotes)-maxQuotesKept:]
	}
	return true
}

// quotedIn counts accepted quotes in the epoch range [from, to].
func (n *NodeRecord) quotedIn(from, to uint64) int {
	lo := sort.Search(len(n.Quotes), func(i int) bool { return n.Quotes[i] >= from })
	hi := sort.Search(len(n.Quotes), func(i int) bool { return n.Quotes[i] > to })
	return hi - lo
}

func (n *NodeRecord) quoted(epoch uint64) bool { return n.quotedIn(epoch, epoch) == 1 }
