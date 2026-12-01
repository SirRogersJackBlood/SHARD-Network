// Command shard-jam is a command-line Jam wallet for the SHARD devnet.
//
//	shard-jam new        [-wallet FILE]                 create a spending key
//	shard-jam address    [-wallet FILE] -out FILE       write your address for senders
//	shard-jam balance    [-wallet FILE]
//	shard-jam deposit    AMOUNT                         1, 10, 100 or 1000 SHRD (devnet: not real funds)
//	shard-jam send       AMOUNT -to ADDRESS-FILE [-fee F]
//	shard-jam withdraw   AMOUNT -to 0xEVMADDRESS [-fee F]
//	shard-jam viewing-key                               export a read-only key for an auditor
//	shard-jam stats
//
// The wallet downloads the whole note feed and nullifier list and works everything out
// locally. DEVNET: spends reveal their witness to the verifier; they are not private yet.
package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"os"
	"strings"

	"shard/node/internal/agent"
	"shard/node/jam"
)

type walletFile struct {
	SpendingKey string `json:"spending_key"`
	Note        string `json:"note"`
}

func parse(fs *flag.FlagSet, args []string) []string {
	var pos []string
	for {
		fs.Parse(args)
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	return pos
}

func amount(s string) (uint64, error) {
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() < 0 {
		return 0, fmt.Errorf("bad amount %q", s)
	}
	r.Mul(r, new(big.Rat).SetInt64(jam.Scale))
	if !r.IsInt() || !r.Num().IsUint64() {
		return 0, fmt.Errorf("amount %q has too many decimals or is too large", s)
	}
	return r.Num().Uint64(), nil
}

func shrd(units uint64) string {
	r := new(big.Rat).SetFrac(new(big.Int).SetUint64(units), big.NewInt(jam.Scale))
	return strings.TrimRight(strings.TrimRight(r.FloatString(9), "0"), ".")
}

func loadWallet(path string) (*jam.Wallet, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w (create one with 'shard-jam new')", err)
	}
	var wf walletFile
	if err := json.Unmarshal(b, &wf); err != nil {
		return nil, err
	}
	raw, err := hex.DecodeString(wf.SpendingKey)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("wallet file has a bad spending key")
	}
	var sk jam.SpendingKey
	copy(sk[:], raw)
	return jam.NewWallet(sk)
}

// sync downloads the public feed, finds this wallet's notes, rebuilds the tree locally and
// marks spent notes. It returns a path function backed by the local tree.
func sync(c *agent.Client, w *jam.Wallet) (func(uint64) (jam.Path, [32]byte, error), error) {
	var feed []jam.FeedEntry
	if err := c.Get("/v1/jam/feed?from=0", &feed); err != nil {
		return nil, err
	}
	var tree jam.Tree
	for _, e := range feed {
		if tree.Append(e.Commitment) != e.Position {
			return nil, errors.New("feed is out of order")
		}
	}
	w.Scan(feed)
	var nfs []string
	if err := c.Get("/v1/jam/nullifiers?from=0", &nfs); err != nil {
		return nil, err
	}
	spent := map[[32]byte]bool{}
	for _, s := range nfs {
		var nf [32]byte
		if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
			copy(nf[:], b)
			spent[nf] = true
		}
	}
	w.Refresh(func(nf [32]byte) bool { return spent[nf] })
	return func(pos uint64) (jam.Path, [32]byte, error) {
		p, err := tree.Path(pos)
		return p, tree.Root(), err
	}, nil
}

func submit(c *agent.Client, tx jam.Tx) error {
	var res struct {
		SettlesAfter string `json:"settles_after"`
	}
	if err := c.Post("/v1/jam/submit", tx, &res); err != nil {
		return err
	}
	fmt.Printf("queued; settles with the batch after %s (small batches may be held up to 3 epochs)\n", res.SettlesAfter)
	return nil
}

func run() error {
	if len(os.Args) < 2 {
		return errors.New("usage: shard-jam new|address|balance|deposit|send|withdraw|viewing-key|stats")
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	walletPath := fs.String("wallet", "jam-wallet.json", "wallet file")
	api := fs.String("api", "http://127.0.0.1:8080", "devnet verifier URL")
	to := fs.String("to", "", "recipient: address file (send) or EVM address (withdraw)")
	out := fs.String("out", "jam-address.json", "where to write your address")
	feeStr := fs.String("fee", "0", "fee in SHRD")
	args := parse(fs, os.Args[2:])
	c := agent.NewClient(*api)

	switch cmd {
	case "new":
		if _, err := os.Stat(*walletPath); err == nil {
			return fmt.Errorf("%s already exists", *walletPath)
		}
		sk, err := jam.NewSpendingKey()
		if err != nil {
			return err
		}
		b, _ := json.MarshalIndent(walletFile{SpendingKey: hex.EncodeToString(sk[:]),
			Note: "Jam spending key: whoever holds this file can spend. Devnet only."}, "", "  ")
		if err := os.WriteFile(*walletPath, b, 0o600); err != nil {
			return err
		}
		fmt.Printf("created %s (keep it private; it controls the funds)\n", *walletPath)
		return nil
	case "stats":
		var st map[string]any
		if err := c.Get("/v1/jam/stats", &st); err != nil {
			return err
		}
		b, _ := json.MarshalIndent(st, "", "  ")
		fmt.Println(string(b))
		return nil
	}

	w, err := loadWallet(*walletPath)
	if err != nil {
		return err
	}
	fee, err := amount(*feeStr)
	if err != nil {
		return err
	}
	switch cmd {
	case "address":
		b, _ := json.Marshal(w.VK.Address())
		if err := os.WriteFile(*out, b, 0o644); err != nil {
			return err
		}
		fmt.Printf("address written to %s (%d bytes; share it with senders)\n", *out, len(b))
	case "viewing-key":
		fmt.Println(w.VK.Export())
		fmt.Fprintln(os.Stderr, "This key lets its holder see notes sent to you. It cannot spend them.")
	case "balance":
		if _, err := sync(c, w); err != nil {
			return err
		}
		unspent := 0
		for _, n := range w.Notes {
			if !n.Spent {
				unspent++
			}
		}
		fmt.Printf("private balance: %s SHRD in %d note(s) (%d spent)\n", shrd(w.Balance()), unspent, len(w.Notes)-unspent)
	case "deposit", "send", "withdraw":
		if len(args) != 1 {
			return fmt.Errorf("usage: shard-jam %s AMOUNT ...", cmd)
		}
		amt, err := amount(args[0])
		if err != nil {
			return err
		}
		var tx jam.Tx
		switch cmd {
		case "deposit":
			fmt.Println("devnet: deposits are not backed by real SHRD")
			tx, err = w.Deposit(amt)
		case "send":
			b, rerr := os.ReadFile(*to)
			if rerr != nil {
				return fmt.Errorf("-to must be an address file: %w", rerr)
			}
			var addr jam.Address
			if err := json.Unmarshal(b, &addr); err != nil {
				return err
			}
			paths, serr := sync(c, w)
			if serr != nil {
				return serr
			}
			tx, err = w.Send(addr, amt, fee, paths)
		case "withdraw":
			if len(*to) != 42 || !strings.HasPrefix(*to, "0x") {
				return errors.New("-to must be an EVM address")
			}
			paths, serr := sync(c, w)
			if serr != nil {
				return serr
			}
			tx, err = w.Withdraw(amt, *to, fee, paths)
		}
		if err != nil {
			return err
		}
		return submit(c, tx)
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "shard-jam:", err)
		os.Exit(1)
	}
}
