// Command shard-rtx encodes files with RedTail-X (4+2) and rebuilds them from any 4 shards.
//
//	shard-rtx encode FILE -out DIR      write shard-0..5.rtx and manifest.json
//	shard-rtx decode DIR -out FILE      rebuild from whatever shards are present
//	shard-rtx prove DIR -shard I -chunk J -out PROOF.json
//	shard-rtx verify DIR PROOF.json     check a storage proof against the manifest
//
// RedTail-X keeps data available; it does not hide it. Encrypt secrets before encoding.
package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"shard/node/redtailx"
)

func shardPath(dir string, i int) string { return filepath.Join(dir, fmt.Sprintf("shard-%d.rtx", i)) }

func loadManifest(dir string) (redtailx.Manifest, error) {
	var m redtailx.Manifest
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, err
	}
	return m, m.Check()
}

// parse lets flags appear before or after positional arguments ("encode FILE -out DIR").
func parse(fs *flag.FlagSet, args []string) {
	var positional []string
	for {
		fs.Parse(args)
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	fs.Parse(positional)
}

type proofFile struct {
	ManifestID string         `json:"manifest_id"`
	Shard      int            `json:"shard"`
	ChunkHex   string         `json:"chunk_hex"`
	Proof      redtailx.Proof `json:"proof"`
}

func run() error {
	if len(os.Args) < 2 {
		return errors.New("usage: shard-rtx encode|decode|prove|verify ...")
	}
	switch os.Args[1] {
	case "encode":
		fs := flag.NewFlagSet("encode", flag.ExitOnError)
		out := fs.String("out", "shards", "output directory")
		parse(fs, os.Args[2:])
		if fs.NArg() != 1 {
			return errors.New("usage: shard-rtx encode FILE -out DIR")
		}
		data, err := os.ReadFile(fs.Arg(0))
		if err != nil {
			return err
		}
		shards, m := redtailx.Encode(data)
		if err := os.MkdirAll(*out, 0o755); err != nil {
			return err
		}
		for i, s := range shards {
			if err := os.WriteFile(shardPath(*out, i), s, 0o644); err != nil {
				return err
			}
		}
		mb, _ := json.MarshalIndent(m, "", "  ")
		if err := os.WriteFile(filepath.Join(*out, "manifest.json"), append(mb, '\n'), 0o644); err != nil {
			return err
		}
		id := m.ID()
		fmt.Printf("encoded %d bytes into 6 shards of %d bytes in %s\nmanifest %x\nany 4 shards rebuild the file\n",
			len(data), m.ShardSize, *out, id)

	case "decode":
		fs := flag.NewFlagSet("decode", flag.ExitOnError)
		out := fs.String("out", "decoded.bin", "output file")
		parse(fs, os.Args[2:])
		if fs.NArg() != 1 {
			return errors.New("usage: shard-rtx decode DIR -out FILE")
		}
		dir := fs.Arg(0)
		m, err := loadManifest(dir)
		if err != nil {
			return err
		}
		shards := make([][]byte, redtailx.N)
		present := 0
		for i := range shards {
			if b, err := os.ReadFile(shardPath(dir, i)); err == nil {
				shards[i] = b
				present++
			}
		}
		data, rejected, err := redtailx.Decode(m, shards)
		for _, i := range rejected {
			fmt.Printf("shard %d does not match the manifest: ignored\n", i)
		}
		if err != nil {
			return fmt.Errorf("%d shard(s) present, %d rejected: %w", present, len(rejected), err)
		}
		if err := os.WriteFile(*out, data, 0o644); err != nil {
			return err
		}
		fmt.Printf("rebuilt %d bytes from %d of 6 shards into %s\n", len(data), present-len(rejected), *out)

	case "prove":
		fs := flag.NewFlagSet("prove", flag.ExitOnError)
		shard := fs.Int("shard", 0, "shard index 0-5")
		chunk := fs.Int("chunk", 0, "chunk index")
		out := fs.String("out", "proof.json", "output file")
		parse(fs, os.Args[2:])
		if fs.NArg() != 1 {
			return errors.New("usage: shard-rtx prove DIR -shard I -chunk J")
		}
		m, err := loadManifest(fs.Arg(0))
		if err != nil {
			return err
		}
		s, err := os.ReadFile(shardPath(fs.Arg(0), *shard))
		if err != nil {
			return err
		}
		c, p, err := redtailx.Prove(s, *chunk)
		if err != nil {
			return err
		}
		id := m.ID()
		b, _ := json.MarshalIndent(proofFile{hex.EncodeToString(id[:]), *shard, hex.EncodeToString(c), p}, "", "  ")
		if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
			return err
		}
		fmt.Printf("proof for shard %d chunk %d (%d bytes, %d siblings) written to %s\n", *shard, *chunk, len(c), len(p.Siblings), *out)

	case "verify":
		if len(os.Args) != 4 {
			return errors.New("usage: shard-rtx verify DIR PROOF.json")
		}
		m, err := loadManifest(os.Args[2])
		if err != nil {
			return err
		}
		b, err := os.ReadFile(os.Args[3])
		if err != nil {
			return err
		}
		var pf proofFile
		if err := json.Unmarshal(b, &pf); err != nil {
			return err
		}
		id := m.ID()
		c, err := hex.DecodeString(pf.ChunkHex)
		if err != nil || pf.ManifestID != hex.EncodeToString(id[:]) || pf.Shard < 0 || pf.Shard >= redtailx.N ||
			!redtailx.VerifyChunk(m.ShardRoots[pf.Shard], int(m.ShardSize), c, pf.Proof) {
			fmt.Println("proof INVALID")
			os.Exit(1)
		}
		fmt.Printf("proof valid: shard %d chunk %d is part of manifest %s\n", pf.Shard, pf.Proof.Index, pf.ManifestID[:16])
	default:
		return fmt.Errorf("unknown command %q", os.Args[1])
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "shard-rtx:", err)
		os.Exit(1)
	}
}
