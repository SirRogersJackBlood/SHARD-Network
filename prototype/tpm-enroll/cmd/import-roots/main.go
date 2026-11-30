// Command import-roots copies EK root and intermediate certificates for the allowlisted
// vendors out of an extracted Microsoft TrustedTpm.cab into roots/, and writes a manifest.
//
//	expand TrustedTpm.cab -F:* <dir>
//	go run ./cmd/import-roots -from <dir> -to roots
//
// Only files that parse as X.509 certificates are copied. Nothing in the bundle is executed.
package main

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Bundle folder name -> TCG vendor ID, for the vendors in allowlist.json.
var vendors = map[string]string{
	"AMD":      "AMD",
	"Infineon": "IFX",
	"Intel":    "INTC",
	"Nuvoton":  "NTC",
	"STMicro":  "STM",
}

func parse(data []byte) *x509.Certificate {
	if b, _ := pem.Decode(data); b != nil {
		data = b.Bytes
	}
	c, err := x509.ParseCertificate(data)
	if err != nil {
		return nil
	}
	return c
}

func main() {
	from := flag.String("from", "", "directory TrustedTpm.cab was expanded into")
	to := flag.String("to", "roots", "destination roots directory")
	label := flag.String("source", "Microsoft TrustedTpm.cab", "source description for the manifest")
	flag.Parse()
	if *from == "" {
		fmt.Fprintln(os.Stderr, "usage: import-roots -from <expanded TrustedTpm.cab dir> [-to roots]")
		os.Exit(2)
	}
	version, _ := os.ReadFile(filepath.Join(*from, "version.txt"))
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(string(version)), "\r", ""), "\n")
	firstLines := lines[:min(2, len(lines))]

	var rows []string
	skipped := 0
	names := make([]string, 0, len(vendors))
	for n := range vendors {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, folder := range names {
		id := vendors[folder]
		dst := filepath.Join(*to, id)
		if err := os.RemoveAll(dst); err != nil {
			panic(err)
		}
		for _, sub := range []string{"RootCA", "IntermediateCA"} {
			files, _ := os.ReadDir(filepath.Join(*from, folder, sub))
			for _, f := range files {
				if f.IsDir() {
					continue
				}
				data, err := os.ReadFile(filepath.Join(*from, folder, sub, f.Name()))
				if err != nil {
					panic(err)
				}
				c := parse(data)
				if c == nil {
					skipped++
					continue
				}
				kind := "intermediate"
				if c.CheckSignatureFrom(c) == nil {
					kind = "root"
				}
				name := strings.ReplaceAll(f.Name(), " ", "_")
				if ext := strings.ToLower(filepath.Ext(name)); ext != ".cer" && ext != ".crt" && ext != ".der" && ext != ".pem" {
					name += ".cer"
				}
				out := filepath.Join(dst, kind, name)
				if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
					panic(err)
				}
				if err := os.WriteFile(out, data, 0o644); err != nil {
					panic(err)
				}
				sum := sha256.Sum256(data)
				rel, _ := filepath.Rel(*to, out)
				rows = append(rows, strings.Join([]string{id, kind, filepath.ToSlash(rel), hex.EncodeToString(sum[:]),
					c.NotAfter.Format("2006-01-02"), strings.ReplaceAll(c.Subject.String(), "\t", " ")}, "\t"))
			}
		}
	}
	sort.Strings(rows)
	header := fmt.Sprintf("# Imported from %s (%s)\n# vendor\tkind\tfile\tsha256\tnot_after\tsubject\n",
		*label, strings.Join(firstLines, " "))
	if err := os.WriteFile(filepath.Join(*to, "MANIFEST.tsv"), []byte(header+strings.Join(rows, "\n")+"\n"), 0o644); err != nil {
		panic(err)
	}
	counts := map[string]int{}
	for _, r := range rows {
		f := strings.SplitN(r, "\t", 3)
		counts[f[0]+" "+f[1]]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%-18s %d\n", k, counts[k])
	}
	fmt.Printf("imported %d certificates, skipped %d non-certificate files\n", len(rows), skipped)
}
