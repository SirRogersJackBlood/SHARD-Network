package redtailx

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

const (
	Version       = 1
	manifestLabel = "SHRD-rtx-manifest v1"
)

// Manifest commits to an encoded object: its length and the root of each of the 6 shards.
// The manifest ID is what the chain records; anyone holding it can check any shard.
type Manifest struct {
	Version    int     `json:"version"`
	K          int     `json:"k"`
	M          int     `json:"m"`
	DataLen    uint64  `json:"data_len"`
	ShardSize  uint32  `json:"shard_size"`
	ChunkSize  uint32  `json:"chunk_size"`
	ShardRoots [N]Hash `json:"shard_roots"`
}

// MarshalJSON writes hashes as hex.
func (h Hash) MarshalJSON() ([]byte, error) { return json.Marshal(hex.EncodeToString(h[:])) }

// UnmarshalJSON reads hex hashes.
func (h *Hash) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	d, err := hex.DecodeString(s)
	if err != nil || len(d) != 32 {
		return errors.New("redtailx: hash must be 64 hex characters")
	}
	copy(h[:], d)
	return nil
}

// canonical is the fixed binary encoding hashed into the manifest ID.
func (m *Manifest) canonical() []byte {
	b := []byte(manifestLabel)
	b = append(b, byte(m.Version), byte(m.K), byte(m.M))
	b = binary.BigEndian.AppendUint64(b, m.DataLen)
	b = binary.BigEndian.AppendUint32(b, m.ShardSize)
	b = binary.BigEndian.AppendUint32(b, m.ChunkSize)
	for _, r := range m.ShardRoots {
		b = append(b, r[:]...)
	}
	return b
}

// ID = SHAKE256(canonical encoding), 32 bytes.
func (m *Manifest) ID() Hash { return shake(m.canonical()) }

// Check rejects manifests this implementation cannot decode.
func (m *Manifest) Check() error {
	if m.Version != Version || m.K != K || m.M != M || m.ChunkSize != ChunkSize {
		return fmt.Errorf("redtailx: unsupported manifest (version %d, %d+%d, chunk %d)", m.Version, m.K, m.M, m.ChunkSize)
	}
	if uint64(m.ShardSize) != uint64(ShardSize(int(m.DataLen))) {
		return errors.New("redtailx: shard size does not match data length")
	}
	return nil
}

// Encode splits data into 6 shards and returns them with their manifest.
func Encode(data []byte) ([][]byte, Manifest) {
	shards := EncodeShards(data)
	m := Manifest{Version: Version, K: K, M: M, DataLen: uint64(len(data)),
		ShardSize: uint32(ShardSize(len(data))), ChunkSize: ChunkSize}
	var wg sync.WaitGroup // hashing dominates, so hash the six shards in parallel
	for i, s := range shards {
		wg.Go(func() { m.ShardRoots[i] = ShardRoot(s) })
	}
	wg.Wait()
	return shards, m
}

// Decode rebuilds the data from whatever shards are available (nil for missing). Shards that do
// not match their root in the manifest are treated as missing, so corruption costs a shard
// rather than silently producing wrong data. It returns the indexes of shards it rejected.
func Decode(m Manifest, shards [][]byte) ([]byte, []int, error) {
	if err := m.Check(); err != nil {
		return nil, nil, err
	}
	if len(shards) != N {
		return nil, nil, fmt.Errorf("redtailx: need %d shard slots, got %d", N, len(shards))
	}
	work := make([][]byte, N)
	var ok [N]bool
	var wg sync.WaitGroup
	for i, s := range shards {
		if s != nil && len(s) == int(m.ShardSize) {
			wg.Go(func() { ok[i] = ShardRoot(s) == m.ShardRoots[i] })
		}
	}
	wg.Wait()
	var rejected []int
	for i, s := range shards {
		if s == nil {
			continue
		}
		if !ok[i] {
			rejected = append(rejected, i)
			continue
		}
		work[i] = s
	}
	if err := ReconstructShards(work); err != nil {
		return nil, rejected, err
	}
	data, err := JoinShards(work, int(m.DataLen))
	return data, rejected, err
}

// Repair rebuilds every missing or corrupt shard, for a node taking over storage duty.
func Repair(m Manifest, shards [][]byte) ([][]byte, error) {
	data, _, err := Decode(m, shards)
	if err != nil {
		return nil, err
	}
	full, again := Encode(data)
	if again.ID() != m.ID() {
		return nil, errors.New("redtailx: repaired shards do not match the manifest")
	}
	return full, nil
}
