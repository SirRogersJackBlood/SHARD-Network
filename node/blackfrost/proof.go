package blackfrost

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Statement is what a transaction's proof proves, in the JSON that shard-spend reads.
type Statement struct {
	Anchor      string   `json:"anchor"`
	Nullifiers  []string `json:"nullifiers"`
	Commitments []string `json:"commitments"`
	Claims      []string `json:"claims"` // tags of the caches claimed
	PublicIn    uint64   `json:"public_in"`
	PublicOut   uint64   `json:"public_out"` // withdrawal plus fee
	Binding     string   `json:"binding"`
}

// SpendWitness is one spent note, known only to the prover.
type SpendWitness struct {
	NK       string   `json:"nk"`
	Value    uint64   `json:"value"`
	Rho      string   `json:"rho"`
	R        string   `json:"r"`
	Position uint64   `json:"position"`
	Siblings []string `json:"siblings"`
}

// OutputWitness is one new note, known only to the prover.
type OutputWitness struct {
	Value uint64 `json:"value"`
	Owner string `json:"owner"`
	Rho   string `json:"rho"`
	R     string `json:"r"`
}

// ClaimWitness is the secret key behind one claimed cache's tag.
type ClaimWitness struct {
	CK string `json:"ck"`
}

// ProveRequest is everything the prover needs.
type ProveRequest struct {
	Statement Statement       `json:"statement"`
	Spends    []SpendWitness  `json:"spends"`
	Outputs   []OutputWitness `json:"outputs"`
	Claims    []ClaimWitness  `json:"claims"`
}

// Prover makes transaction proofs (the wallet side).
type Prover interface {
	Prove(req ProveRequest) (json.RawMessage, error)
}

// Verifier checks transaction proofs (the pool side).
type Verifier interface {
	Verify(st Statement, proof json.RawMessage) error
}

func hx(d [32]byte) string { return hex.EncodeToString(d[:]) }

// Binding is a digest of everything in the transaction except its proof. The proof commits to
// it, so nobody can move a valid proof onto a changed transaction (a different withdrawal
// recipient or ciphertext, say).
func (tx Tx) Binding() [32]byte {
	tx.Proof = nil
	b, _ := json.Marshal(tx)
	return hash32("SHRD-spend-bind v1", b)
}

// Statement is the public statement this transaction's proof must prove.
func (tx Tx) Statement() Statement {
	st := Statement{
		Anchor:      hx(tx.Anchor),
		Nullifiers:  []string{},
		Commitments: []string{},
		Claims:      []string{},
		PublicIn:    tx.PublicIn,
		PublicOut:   tx.PublicOut + tx.Fee,
		Binding:     hx(tx.Binding()),
	}
	for _, in := range tx.Inputs {
		st.Nullifiers = append(st.Nullifiers, hx(in.Nullifier))
	}
	for _, o := range tx.Outputs {
		st.Commitments = append(st.Commitments, hx(o.Commitment))
	}
	for _, c := range tx.Claims {
		st.Claims = append(st.Claims, hx(c.Tag))
	}
	return st
}

// SpendTool runs the shard-spend program (zk/spend-circuit) to prove and verify.
type SpendTool struct {
	Path string
}

// FindSpendTool looks for shard-spend in $SHARD_SPEND, next to this program, then on the PATH.
func FindSpendTool() (SpendTool, error) {
	if p := os.Getenv("SHARD_SPEND"); p != "" {
		return SpendTool{Path: p}, nil
	}
	name := "shard-spend"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(p); err == nil {
			return SpendTool{Path: p}, nil
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return SpendTool{Path: p}, nil
	}
	return SpendTool{}, errors.New("shard-spend not found: build zk/spend-circuit (cargo build --release) and put it next to this program, on the PATH, or in $SHARD_SPEND")
}

func (t SpendTool) run(arg string, in any) ([]byte, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(t.Path, arg)
	cmd.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	return stdout.Bytes(), nil
}

// Prove runs `shard-spend prove`.
func (t SpendTool) Prove(req ProveRequest) (json.RawMessage, error) {
	out, err := t.run("prove", req)
	if err != nil {
		return nil, fmt.Errorf("proving failed: %w", err)
	}
	var res struct {
		Proof json.RawMessage `json:"proof"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, err
	}
	return res.Proof, nil
}

// Verify runs `shard-spend verify`.
func (t SpendTool) Verify(st Statement, proof json.RawMessage) error {
	if len(proof) == 0 {
		return errors.New("transaction has no proof")
	}
	_, err := t.run("verify", struct {
		Statement Statement       `json:"statement"`
		Proof     json.RawMessage `json:"proof"`
	}{st, proof})
	if err != nil {
		return fmt.Errorf("proof rejected: %w", err)
	}
	return nil
}
