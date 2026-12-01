// Command shard-node runs a SHARD node: enroll once, then answer every epoch's TPM challenge.
//
//	shard-node enroll -verifier URL -operator 0x... [-name NAME]   (administrator on Windows)
//	shard-node run                                                  (no elevation needed)
//	shard-node status
//	shard-node remove
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"shard/node/internal/agent"
	"shard/node/internal/host"
)

var version = "dev"

func usage() {
	fmt.Fprintf(os.Stderr, `shard-node %s

Commands:
  enroll   enroll this machine's TPM with a verifier (run once; administrator on Windows)
  run      answer one TPM challenge per epoch until stopped
  status   show this node's local state and the verifier's view of it
  remove   delete this machine's attestation key and node state
  version  print the version

Run 'shard-node <command> -h' for the flags of each command.
`, version)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	logger := log.New(os.Stdout, "shard-node ", log.LstdFlags)
	logf := func(f string, a ...any) { logger.Printf(f, a...) }

	switch os.Args[1] {
	case "enroll":
		fs := flag.NewFlagSet("enroll", flag.ExitOnError)
		verifier := fs.String("verifier", "http://127.0.0.1:8080", "verifier URL")
		operator := fs.String("operator", "", "EVM address that will own this node's stake (required)")
		name := fs.String("name", "", "optional public name for this node (max 32 characters)")
		state := fs.String("state", agent.DefaultStatePath(), "state file")
		fs.Parse(os.Args[2:])
		if *operator == "" {
			fmt.Fprintln(os.Stderr, "-operator is required")
			os.Exit(2)
		}
		if _, err := os.Stat(*state); err == nil {
			fmt.Fprintf(os.Stderr, "already enrolled (%s exists). Delete it to enroll again.\n", *state)
			os.Exit(1)
		}
		st, err := agent.Enroll(agent.EnrollOptions{Verifier: *verifier, Operator: *operator, Name: *name, StatePath: *state, Logf: logf})
		if err != nil {
			logger.Fatalf("enrollment failed: %v", err)
		}
		logf("enrolled as node %s; state saved to %s", st.NodeID, *state)
		logf("next: run 'shard-node run' (it does not need administrator rights)")

	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		state := fs.String("state", agent.DefaultStatePath(), "state file")
		fs.Parse(os.Args[2:])
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := agent.Run(ctx, *state, logf); err != nil {
			logger.Fatal(err)
		}

	case "status":
		fs := flag.NewFlagSet("status", flag.ExitOnError)
		state := fs.String("state", agent.DefaultStatePath(), "state file")
		fs.Parse(os.Args[2:])
		st, err := agent.Load(*state)
		if err != nil {
			logger.Fatal(err)
		}
		fmt.Printf("node      %s (%s)\noperator  %s\nverifier  %s\nenrolled  %s\nseed      protected by %s\n",
			st.NodeID, st.Name, st.Operator, st.Verifier, st.EnrolledAt.Format(time.RFC3339), st.SeedProtect)
		if !st.LastQuoteAt.IsZero() {
			fmt.Printf("last quote epoch %d at %s\n", st.LastEpoch, st.LastQuoteAt.Format(time.RFC3339))
		}
		if st.LastError != "" {
			fmt.Printf("last error %s\n", st.LastError)
		}
		var view map[string]any
		if err := agent.NewClient(st.Verifier).Get("/v1/nodes/"+st.NodeID, &view); err != nil {
			fmt.Printf("verifier  unreachable: %v\n", err)
			return
		}
		b, _ := json.MarshalIndent(map[string]any{"status": view["status"], "tier": view["tier"],
			"uptime_30d": view["uptime_30d"], "relay": view["relay"]}, "", "  ")
		fmt.Printf("verifier view:\n%s\n", b)

	case "remove":
		fs := flag.NewFlagSet("remove", flag.ExitOnError)
		state := fs.String("state", agent.DefaultStatePath(), "state file")
		fs.Parse(os.Args[2:])
		st, err := agent.Load(*state)
		if err != nil {
			logger.Fatal(err)
		}
		if st.AKName != "" {
			if err := host.DeleteAK(st.AKName); err != nil {
				logger.Printf("warning: could not delete attestation key %s: %v", st.AKName, err)
			}
		}
		if err := os.Remove(*state); err != nil {
			logger.Fatal(err)
		}
		logf("removed node %s from this machine (attestation key and local state deleted)", st.NodeID)
		logf("the verifier still remembers this TPM; on a devnet, delete its state file to start over")

	case "version", "-version", "--version":
		fmt.Println("shard-node", version)
	default:
		usage()
		os.Exit(2)
	}
}
