package kmac

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func seq(start, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(start + i)
	}
	return b
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// NIST SP 800-185 KMAC256 samples #4–#6 (csrc.nist.gov "KMAC_samples.pdf").
// Key = 0x40..0x5F for all three; L = 512 bits.
func TestNISTSamples(t *testing.T) {
	key := seq(0x40, 32)
	cases := []struct {
		name   string
		data   []byte
		custom string
		want   string
	}{
		{"sample4", seq(0, 4), "My Tagged Application",
			"20c570c31346f703c9ac36c61c03cb64c3970d0cfc787e9b79599d273a68d2f7f69d4cc3de9d104a351689f27cf6f5951f0103f33f4f24871024d9c27773a8dd"},
		{"sample5", seq(0, 200), "",
			"75358cf39e41494e949707927cee0af20a3ff553904c86b08f21cc414bcfd691589d27cf5e15369cbbff8b9a4c2eb17800855d0235ff635da82533ec6b759b69"},
		{"sample6", seq(0, 200), "My Tagged Application",
			"b58618f71f92e1d56c1b8c55ddd7cd188b97b4ca4d99831eb2699a837da2e4d970fbacfde50033aea585f1a2708510c32d07880801bd182898fe476876fc8965"},
	}
	for _, c := range cases {
		got := Sum256(key, c.data, 64, []byte(c.custom))
		if !bytes.Equal(got, mustHex(t, c.want)) {
			t.Errorf("%s: got %x", c.name, got)
		}
	}
}

func TestEncodings(t *testing.T) {
	if got := leftEncode(0); !bytes.Equal(got, []byte{1, 0}) {
		t.Errorf("left_encode(0) = %x", got)
	}
	if got := leftEncode(136); !bytes.Equal(got, []byte{1, 136}) {
		t.Errorf("left_encode(136) = %x", got)
	}
	if got := leftEncode(256); !bytes.Equal(got, []byte{2, 1, 0}) {
		t.Errorf("left_encode(256) = %x", got)
	}
	if got := rightEncode(512); !bytes.Equal(got, []byte{2, 0, 2}) {
		t.Errorf("right_encode(512) = %x", got)
	}
	if got := bytepad([]byte{1}, 4); !bytes.Equal(got, []byte{1, 4, 1, 0}) {
		t.Errorf("bytepad = %x", got)
	}
}
