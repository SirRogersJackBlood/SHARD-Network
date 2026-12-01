// Package host collects machine facts for the enrollment report and does OS-specific cleanup.
package host

import "runtime"

// Info describes the machine, for the "which laptops work" dataset.
type Info struct {
	OS           string   `json:"os"`
	Arch         string   `json:"arch"`
	Manufacturer string   `json:"manufacturer,omitempty"`
	Model        string   `json:"model,omitempty"`
	CPU          string   `json:"cpu,omitempty"`
	Elevated     bool     `json:"elevated"`
	TPMNotes     []string `json:"tpm_os_notes,omitempty"`
}

// Collect gathers what the OS can tell us without elevation.
func Collect() Info {
	i := Info{OS: runtime.GOOS, Arch: runtime.GOARCH}
	collect(&i)
	return i
}
