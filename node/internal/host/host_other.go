//go:build !windows

package host

import (
	"crypto/rsa"
	"os"
	"strings"
)

func collect(i *Info) {
	i.Elevated = os.Geteuid() == 0
	read := func(p string) string {
		b, _ := os.ReadFile(p)
		return strings.TrimSpace(string(b))
	}
	i.Manufacturer = read("/sys/class/dmi/id/sys_vendor")
	i.Model = read("/sys/class/dmi/id/product_name")
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "model name") {
				if _, v, ok := strings.Cut(l, ":"); ok {
					i.CPU = strings.TrimSpace(v)
				}
				break
			}
		}
	}
}

// DeleteAK is a no-op off Windows: go-attestation's Linux AKs are not persisted.
func DeleteAK(string) error { return nil }

// TPMEKPublic returns nil off Windows: go-attestation reads the EK from the TPM directly.
func TPMEKPublic() (*rsa.PublicKey, error) { return nil, nil }
