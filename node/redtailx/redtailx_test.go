package redtailx

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha3"
	"encoding/hex"
	"encoding/json"
	"math/rand/v2"
	"os"
	"testing"
)

type vectorFile struct {
	Field struct {
		Poly   int      `json:"poly"`
		Inv    []int    `json:"inv"`
		Parity [][]byte `json:"parity_matrix"`
	} `json:"field"`
	Vectors []struct {
		Name      string  `json:"name"`
		DataHex   *string `json:"data_hex"`
		DataShake *struct {
			Label string `json:"label"`
			Len   int    `json:"len"`
		} `json:"data_shake"`
		ShardSize  int      `json:"shard_size"`
		ShardSHA   []string `json:"shard_sha256"`
		ShardRoots []string `json:"shard_roots"`
		ManifestID string   `json:"manifest_id"`
		ShardsHex  []string `json:"shards_hex"`
		Proof      *struct {
			Shard    int      `json:"shard"`
			Index    int      `json:"index"`
			Siblings []string `json:"siblings"`
		} `json:"proof"`
	} `json:"vectors"`
}

func loadVectors(t *testing.T) vectorFile {
	t.Helper()
	b, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectorFile
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func payload(label string, n int) []byte {
	h := sha3.NewSHAKE256()
	h.Write([]byte("SHRD-rtx-vector " + label))
	out := make([]byte, n)
	h.Read(out)
	return out
}

// The Go code must agree byte for byte with the independent Python reference.
func TestReferenceVectors(t *testing.T) {
	vf := loadVectors(t)
	if vf.Field.Poly != fieldPoly {
		t.Fatalf("field polynomial %#x, reference %#x", fieldPoly, vf.Field.Poly)
	}
	for a := 1; a < 256; a++ {
		if int(gfInv(byte(a))) != vf.Field.Inv[a] {
			t.Fatalf("inverse of %d differs from reference", a)
		}
	}
	for i := 0; i < M; i++ {
		if !bytes.Equal(generator[K+i][:], vf.Field.Parity[i]) {
			t.Fatalf("parity row %d = %v, reference %v", i, generator[K+i], vf.Field.Parity[i])
		}
	}
	for _, v := range vf.Vectors {
		var data []byte
		if v.DataHex != nil {
			data, _ = hex.DecodeString(*v.DataHex)
		} else {
			data = payload(v.DataShake.Label, v.DataShake.Len)
		}
		shards, m := Encode(data)
		if int(m.ShardSize) != v.ShardSize {
			t.Errorf("%s: shard size %d, reference %d", v.Name, m.ShardSize, v.ShardSize)
		}
		for i, s := range shards {
			sum := sha256.Sum256(s)
			if hex.EncodeToString(sum[:]) != v.ShardSHA[i] {
				t.Errorf("%s: shard %d differs from reference", v.Name, i)
			}
			if hex.EncodeToString(m.ShardRoots[i][:]) != v.ShardRoots[i] {
				t.Errorf("%s: shard %d root differs from reference", v.Name, i)
			}
			if v.ShardsHex != nil && hex.EncodeToString(s) != v.ShardsHex[i] {
				t.Errorf("%s: shard %d bytes differ", v.Name, i)
			}
		}
		id := m.ID()
		if hex.EncodeToString(id[:]) != v.ManifestID {
			t.Errorf("%s: manifest ID differs from reference", v.Name)
		}
		if v.Proof != nil {
			c, p, err := Prove(shards[v.Proof.Shard], v.Proof.Index)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Siblings) != len(v.Proof.Siblings) {
				t.Fatalf("%s: %d siblings, reference %d", v.Name, len(p.Siblings), len(v.Proof.Siblings))
			}
			for i, s := range p.Siblings {
				if hex.EncodeToString(s[:]) != v.Proof.Siblings[i] {
					t.Errorf("%s: sibling %d differs", v.Name, i)
				}
			}
			if !VerifyChunk(m.ShardRoots[v.Proof.Shard], int(m.ShardSize), c, p) {
				t.Errorf("%s: reference proof does not verify", v.Name)
			}
		}
	}
}

func TestFieldInverses(t *testing.T) {
	for a := 1; a < 256; a++ {
		if gfMul(byte(a), gfInv(byte(a))) != 1 {
			t.Fatalf("a·a⁻¹ != 1 for a=%d", a)
		}
	}
}

// Every choice of K rows of the generator must be invertible: that is the "any 4 of 6" promise.
func TestAnyFourOfSixIsInvertible(t *testing.T) {
	count := 0
	for mask := 0; mask < 1<<N; mask++ {
		var rows [][]byte
		for i := 0; i < N; i++ {
			if mask&(1<<i) != 0 {
				rows = append(rows, generator[i][:])
			}
		}
		if len(rows) != K {
			continue
		}
		count++
		if _, ok := invertMatrix(rows); !ok {
			t.Fatalf("rows %06b are singular", mask)
		}
	}
	if count != 15 {
		t.Fatalf("checked %d subsets, want 15", count)
	}
}

func TestEveryErasurePattern(t *testing.T) {
	for _, n := range []int{0, 1, 3, 4, 5, 1023, 4096, 10_001} {
		data := payload("pattern", n)
		shards, m := Encode(data)
		patterns := 0
		for mask := 0; mask < 1<<N; mask++ {
			lost := 0
			in := make([][]byte, N)
			for i := 0; i < N; i++ {
				if mask&(1<<i) != 0 {
					lost++
				} else {
					in[i] = bytes.Clone(shards[i]) // keeps empty shards non-nil
				}
			}
			got, _, err := Decode(m, in)
			if lost <= M {
				patterns++
				if err != nil || !bytes.Equal(got, data) {
					t.Fatalf("n=%d lost %06b: %v", n, mask, err)
				}
			} else if err != ErrTooFewShards {
				t.Fatalf("n=%d lost %06b: want ErrTooFewShards, got %v", n, mask, err)
			}
		}
		if patterns != 22 { // 1 + 6 + 15
			t.Fatalf("checked %d recoverable patterns, want 22", patterns)
		}
	}
}

func TestCorruptShardIsRejectedNotTrusted(t *testing.T) {
	data := payload("corrupt", 9000)
	shards, m := Encode(data)
	shards[1][100] ^= 0xFF
	shards[4][7] ^= 0x01
	got, rejected, err := Decode(m, shards)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("two corrupt shards should be survivable: %v", err)
	}
	if len(rejected) != 2 || rejected[0] != 1 || rejected[1] != 4 {
		t.Fatalf("rejected %v, want [1 4]", rejected)
	}
	shards[0][0] ^= 0x01 // a third corruption: only 3 good shards remain
	if _, _, err := Decode(m, shards); err != ErrTooFewShards {
		t.Fatalf("want ErrTooFewShards with three corrupt shards, got %v", err)
	}
}

func TestRepairRestoresIdenticalShards(t *testing.T) {
	data := payload("repair", 7777)
	shards, m := Encode(data)
	in := [][]byte{nil, shards[1], shards[2], nil, shards[4], shards[5]}
	full, err := Repair(m, in)
	if err != nil {
		t.Fatal(err)
	}
	for i := range full {
		if !bytes.Equal(full[i], shards[i]) {
			t.Fatalf("repaired shard %d differs", i)
		}
	}
}

func TestProofsForEveryChunkAndTampering(t *testing.T) {
	data := payload("proofs", 30_000)
	shards, m := Encode(data)
	for s := range shards {
		for i := 0; i < Chunks(len(shards[s])); i++ {
			c, p, err := Prove(shards[s], i)
			if err != nil || !VerifyChunk(m.ShardRoots[s], int(m.ShardSize), c, p) {
				t.Fatalf("shard %d chunk %d: proof does not verify", s, i)
			}
			bad := append([]byte(nil), c...)
			bad[0] ^= 1
			if VerifyChunk(m.ShardRoots[s], int(m.ShardSize), bad, p) {
				t.Fatalf("tampered chunk accepted")
			}
			if VerifyChunk(m.ShardRoots[(s+1)%N], int(m.ShardSize), c, p) {
				t.Fatalf("proof accepted against another shard's root")
			}
		}
	}
	c, p, _ := Prove(shards[0], 3)
	p.Index = 2 // claim the chunk sits elsewhere
	if VerifyChunk(m.ShardRoots[0], int(m.ShardSize), c, p) {
		t.Fatal("chunk accepted at the wrong index")
	}
	c, p, _ = Prove(shards[0], 0)
	if VerifyChunk(m.ShardRoots[0], int(m.ShardSize), c[:len(c)-1], p) {
		t.Fatal("short chunk accepted")
	}
}

func TestManifestRejectsMismatches(t *testing.T) {
	_, m := Encode(payload("m", 100))
	bad := m
	bad.ShardSize++
	if bad.Check() == nil {
		t.Fatal("wrong shard size accepted")
	}
	bad = m
	bad.K = 3
	if bad.Check() == nil {
		t.Fatal("unsupported layout accepted")
	}
	b, _ := json.Marshal(m)
	var back Manifest
	if err := json.Unmarshal(b, &back); err != nil || back.ID() != m.ID() {
		t.Fatalf("manifest JSON round trip: %v", err)
	}
}

func TestRandomDataAndLosses(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		data := make([]byte, r.IntN(20_000))
		for i := range data {
			data[i] = byte(r.Uint32())
		}
		shards, m := Encode(data)
		for _, i := range r.Perm(N)[:r.IntN(M+1)] {
			shards[i] = nil
		}
		got, _, err := Decode(m, shards)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("len %d: %v", len(data), err)
		}
	}
}

func FuzzEncodeDecode(f *testing.F) {
	f.Add([]byte("shards"), uint8(0b000011))
	f.Add([]byte{}, uint8(0))
	f.Fuzz(func(t *testing.T, data []byte, lose uint8) {
		shards, m := Encode(data)
		lost := 0
		for i := 0; i < N && lost < M; i++ {
			if lose&(1<<i) != 0 {
				shards[i] = nil
				lost++
			}
		}
		got, _, err := Decode(m, shards)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("round trip failed: %v", err)
		}
	})
}

func BenchmarkEncode1MiB(b *testing.B) {
	data := payload("bench", 1<<20)
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		Encode(data)
	}
}

func BenchmarkDecodeTwoLost1MiB(b *testing.B) {
	data := payload("bench", 1<<20)
	shards, m := Encode(data)
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		in := [][]byte{nil, shards[1], nil, shards[3], shards[4], shards[5]}
		if _, _, err := Decode(m, in); err != nil {
			b.Fatal(err)
		}
	}
}
