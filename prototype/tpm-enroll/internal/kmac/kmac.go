// Package kmac implements KMAC256 from NIST SP 800-185 on top of the standard library's
// cSHAKE256. It is the key-derivation function in the SHARD cryptography register.
package kmac

import "crypto/sha3"

// rate is the cSHAKE256 / KMAC256 block size in bytes (SP 800-185, Section 8.1).
const rate = 136

// leftEncode is left_encode(x) from SP 800-185, Section 2.3.1.
func leftEncode(x uint64) []byte {
	n := 1
	for v := x >> 8; v > 0; v >>= 8 {
		n++
	}
	out := make([]byte, n+1)
	out[0] = byte(n)
	for i := n; i >= 1; i-- {
		out[i] = byte(x)
		x >>= 8
	}
	return out
}

// rightEncode is right_encode(x) from SP 800-185, Section 2.3.1.
func rightEncode(x uint64) []byte {
	l := leftEncode(x)
	n := l[0]
	return append(l[1:], n)
}

// encodeString is encode_string(S) from SP 800-185, Section 2.3.2.
func encodeString(s []byte) []byte {
	return append(leftEncode(uint64(len(s))*8), s...)
}

// bytepad is bytepad(X, w) from SP 800-185, Section 2.3.3.
func bytepad(x []byte, w int) []byte {
	out := append(leftEncode(uint64(w)), x...)
	for len(out)%w != 0 {
		out = append(out, 0)
	}
	return out
}

// Sum256 returns KMAC256(key, data, 8*outLen, custom) with outLen bytes of output.
func Sum256(key, data []byte, outLen int, custom []byte) []byte {
	h := sha3.NewCSHAKE256([]byte("KMAC"), custom)
	h.Write(bytepad(encodeString(key), rate))
	h.Write(data)
	h.Write(rightEncode(uint64(outLen) * 8))
	out := make([]byte, outLen)
	h.Read(out)
	return out
}
