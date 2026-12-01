// Command shard-verifier runs a local SHARD devnet verifier: enrollment, per-epoch TPM
// challenges, uptime and Relay tracking, and the read-only operator API used by the console.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"shard/node/internal/devnet"
	"shard/node/internal/verifier"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "address to listen on")
	data := flag.String("data", "devnet-state.json", "state file (created if missing)")
	epoch := flag.Int("epoch", 60, "epoch length in seconds")
	window := flag.Uint64("relay-window", 30, "Relay qualification window, in epochs")
	allow := flag.String("allowlist", "allowlist.json", "vendor allowlist")
	roots := flag.String("roots", "roots", "trusted vendor root and intermediate certificates")
	flag.Parse()

	logger := log.New(os.Stdout, "shard-verifier ", log.LstdFlags|log.LUTC)
	v, err := verifier.Load(*allow, *roots)
	if err != nil {
		logger.Fatalf("loading allowlist and roots: %v", err)
	}
	if len(v.RootNames) == 0 {
		logger.Fatalf("no vendor roots found in %s", *roots)
	}
	srv, err := devnet.New(devnet.Config{
		DataPath: *data, EpochSeconds: *epoch, ChainID: "shard-devnet",
		RelayTarget: 0.95, RelayWindow: *window, BudgetPerEpoch: 100, Alpha: 0.6, Rho: 2,
		MinSelfBond: 10_000, DelegationCap: 40_000, GenesisLockDays: 90, CommissionMax: 0.2, GenesisCohortSize: 1000,
	}, v, logger)
	if err != nil {
		logger.Fatal(err)
	}
	srv.StartBlackfrost()
	logger.Printf("devnet verifier on http://%s (epoch %ds, Relay window %d epochs, %d vendor roots)",
		*listen, *epoch, *window, len(v.RootNames))
	hs := &http.Server{Addr: *listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	logger.Fatal(hs.ListenAndServe())
}
