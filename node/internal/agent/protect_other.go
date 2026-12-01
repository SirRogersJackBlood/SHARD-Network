//go:build !windows

package agent

// Off Windows the seed is stored as-is in a 0600 file owned by the service user. The SHARD
// node image replaces this with sealing to the TPM's PCR policy (docs/node-os-attestation.md).
const seedProtection = "file-0600"

func protectSeed(seed []byte) ([]byte, error) { return append([]byte(nil), seed...), nil }
func unprotectSeed(p []byte) ([]byte, error)  { return append([]byte(nil), p...), nil }
