//go:build windows

package host

import (
	"bufio"
	"bytes"
	"crypto/rsa"
	"encoding/binary"
	"fmt"
	"math/big"
	"os/exec"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func collect(i *Info) {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, registry.QUERY_VALUE); err == nil {
		i.Manufacturer, _, _ = k.GetStringValue("SystemManufacturer")
		i.Model, _, _ = k.GetStringValue("SystemProductName")
		k.Close()
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE); err == nil {
		s, _, _ := k.GetStringValue("ProcessorNameString")
		i.CPU = strings.TrimSpace(s)
		k.Close()
	}
	i.TPMNotes = tpmtoolNotes()
	i.Elevated = windows.GetCurrentProcessToken().IsElevated()
}

// tpmtoolNotes reports Windows' own assessment of the TPM, notably known firmware
// vulnerabilities such as ADV190024 (TPM-FAIL). The output is English-only for now.
func tpmtoolNotes() []string {
	out, err := exec.Command("tpmtool", "getdeviceinformation").Output()
	if err != nil {
		return []string{"tpmtool unavailable: " + err.Error()}
	}
	var notes []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	vuln := false
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(sc.Text()), "-"))
		switch {
		case strings.HasPrefix(line, "TPM Manufacturer Version:"),
			strings.HasPrefix(line, "TPM Has Vulnerable Firmware:"),
			strings.HasPrefix(line, "TPM Firmware Vulnerability:"),
			strings.HasPrefix(line, "Ready For Attestation:"):
			notes = append(notes, line)
			vuln = strings.HasPrefix(line, "TPM Firmware Vulnerability:")
		case vuln && line != "":
			notes = append(notes, line)
			vuln = false
		}
	}
	return notes
}

var (
	ncrypt                    = windows.NewLazySystemDLL("ncrypt.dll")
	procOpenStorageProvider   = ncrypt.NewProc("NCryptOpenStorageProvider")
	procOpenKey               = ncrypt.NewProc("NCryptOpenKey")
	procDeleteKey             = ncrypt.NewProc("NCryptDeleteKey")
	procFreeObject            = ncrypt.NewProc("NCryptFreeObject")
	platformCryptoProviderStr = "Microsoft Platform Crypto Provider"
)

var procGetProperty = ncrypt.NewProc("NCryptGetProperty")

// TPMEKPublic reads the RSA EK public key that the Platform Crypto Provider itself uses
// (property PCP_EKPUB, a BCRYPT_RSAKEY_BLOB). go-attestation takes the EK from the cached
// certificate on Windows, so without this the cert-vs-TPM key comparison would be circular.
func TPMEKPublic() (*rsa.PublicKey, error) {
	prov, _ := windows.UTF16PtrFromString(platformCryptoProviderStr)
	prop, _ := windows.UTF16PtrFromString("PCP_EKPUB")
	var hProv uintptr
	if r, _, _ := procOpenStorageProvider.Call(uintptr(unsafe.Pointer(&hProv)), uintptr(unsafe.Pointer(prov)), 0); r != 0 {
		return nil, fmt.Errorf("NCryptOpenStorageProvider: 0x%X", r)
	}
	defer procFreeObject.Call(hProv)
	var size uint32
	if r, _, _ := procGetProperty.Call(hProv, uintptr(unsafe.Pointer(prop)), 0, 0, uintptr(unsafe.Pointer(&size)), 0); r != 0 {
		return nil, fmt.Errorf("NCryptGetProperty(PCP_EKPUB) size: 0x%X", r)
	}
	buf := make([]byte, size)
	if r, _, _ := procGetProperty.Call(hProv, uintptr(unsafe.Pointer(prop)), uintptr(unsafe.Pointer(&buf[0])), uintptr(size), uintptr(unsafe.Pointer(&size)), 0); r != 0 {
		return nil, fmt.Errorf("NCryptGetProperty(PCP_EKPUB): 0x%X", r)
	}
	buf = buf[:size]
	// BCRYPT_RSAKEY_BLOB: Magic, BitLength, cbPublicExp, cbModulus, cbPrime1, cbPrime2 (u32 LE).
	if len(buf) < 24 || binary.LittleEndian.Uint32(buf) != 0x31415352 { // "RSA1"
		return nil, fmt.Errorf("unexpected PCP_EKPUB blob (%d bytes)", len(buf))
	}
	cbExp := int(binary.LittleEndian.Uint32(buf[8:]))
	cbMod := int(binary.LittleEndian.Uint32(buf[12:]))
	if len(buf) < 24+cbExp+cbMod {
		return nil, fmt.Errorf("truncated PCP_EKPUB blob")
	}
	e := new(big.Int).SetBytes(buf[24 : 24+cbExp])
	n := new(big.Int).SetBytes(buf[24+cbExp : 24+cbExp+cbMod])
	return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
}

// DeleteAK removes the persisted attestation key that go-attestation creates through the
// Platform Crypto Provider. Closing the AK only frees the handle; the key stays on disk.
func DeleteAK(name string) error {
	prov, err := windows.UTF16PtrFromString(platformCryptoProviderStr)
	if err != nil {
		return err
	}
	keyName, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var hProv, hKey uintptr
	if r, _, _ := procOpenStorageProvider.Call(uintptr(unsafe.Pointer(&hProv)), uintptr(unsafe.Pointer(prov)), 0); r != 0 {
		return fmt.Errorf("NCryptOpenStorageProvider: 0x%X", r)
	}
	defer procFreeObject.Call(hProv)
	if r, _, _ := procOpenKey.Call(hProv, uintptr(unsafe.Pointer(&hKey)), uintptr(unsafe.Pointer(keyName)), 0, 0); r != 0 {
		return fmt.Errorf("NCryptOpenKey(%s): 0x%X", name, r)
	}
	// NCryptDeleteKey frees the handle whether or not it succeeds.
	if r, _, _ := procDeleteKey.Call(hKey, 0); r != 0 {
		return fmt.Errorf("NCryptDeleteKey(%s): 0x%X", name, r)
	}
	return nil
}
