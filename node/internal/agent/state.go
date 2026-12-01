// Package agent is the node side of SHARD: enrollment against a verifier, then answering one
// TPM challenge per epoch.
package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// State is the node's local record. The identity seed is protected at rest (DPAPI on
// Windows; a root-only file elsewhere until the SHARD node image seals it to the TPM).
type State struct {
	Verifier      string    `json:"verifier"`
	NodeID        string    `json:"node_id"`
	Operator      string    `json:"operator"`
	Name          string    `json:"name,omitempty"`
	AKName        string    `json:"ak_name,omitempty"` // Windows key-store name, for cleanup
	AKBlob        []byte    `json:"ak_blob"`
	ProtectedSeed []byte    `json:"protected_seed"`
	SeedProtect   string    `json:"seed_protection"`
	IdentityPK    []byte    `json:"identity_pk"`
	EnrolledAt    time.Time `json:"enrolled_at"`
	LastEpoch     uint64    `json:"last_epoch"`
	LastQuoteAt   time.Time `json:"last_quote_at,omitempty"`
	LastError     string    `json:"last_error,omitempty"`
}

// DefaultStatePath is per-user on Windows (the attestation key lives in the user's key store)
// and system-wide elsewhere.
func DefaultStatePath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "SHARD", "node", "state.json")
	}
	return "/var/lib/shard-node/state.json"
}

// Load reads the state file.
func Load(path string) (*State, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("this machine is not enrolled yet: run 'shard-node enroll' first")
	}
	if err != nil {
		return nil, err
	}
	var s State
	return &s, json.Unmarshal(b, &s)
}

// Save writes the state file atomically, readable only by its owner.
func (s *State) Save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
