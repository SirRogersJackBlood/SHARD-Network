# Node spec: OS image and attestation

## Node OS image

- **A dedicated bootable image:** a signed unified kernel image (UKI, built with
  [systemd-ukify](https://www.freedesktop.org/software/systemd/man/latest/ukify.html)) plus a
  read-only dm-verity root filesystem. It runs from USB or its own partition and does not touch
  the owner's everyday OS.
- **Reproducible.** Anyone can rebuild the image from source and get the same UKI hash, so the
  expected PCR values are publicly checkable.
- **No writable code paths.** Everything executable is on the verity-protected root. State
  (encrypted shares, chain data) lives on a separate data partition mounted `noexec`. Linux IMA
  covers anything that remains after boot.

## Measured boot and PCR policy

The policy checks only the PCRs the SHARD image controls. Firmware PCRs (0–3, 5–6) vary by
laptop model and firmware version, so they are **not** allowlisted.

| PCR | Contents (per the [UAPI Linux TPM PCR Registry](https://uapi-group.org/specifications/specs/linux_tpm_pcr_registry/)) | In policy |
|---|---|---|
| 7 | Secure Boot state and the keys/hashes that validated the boot chain | Yes |
| 4 | Boot loader / UKI PE binary hashes | Yes |
| 8–9 | Kernel command line and files read by the loader; initrd measured by the kernel | Yes, where used |
| 11 | UKI sections measured by systemd-stub (kernel, initrd, cmdline, os-release) and boot phases | Yes |
| 0–3, 5–6 | Firmware, option ROMs, platform configuration | No |

The exact PCR set is confirmed in Phase 1 against the reference image using
[systemd-pcrlock](https://www.freedesktop.org/software/systemd/man/latest/systemd-pcrlock.html),
because some firmware loads extra applications that appear in PCR 4.

## Sealing

The node's signing seed and its threshold-key share are sealed to the PCR policy above. If the
OS is modified, they will not unseal.

- **Updates must not brick nodes.** Sealing uses a *signed* PCR policy (`TPM2_PolicyAuthorize`):
  secrets are bound to "any PCR 11 value signed by the SHARD release key" rather than to one
  literal hash, so a new release unseals without re-enrolment.
- **Secure Boot database updates change PCR 7.** A `dbx` revocation update forces a reseal; the
  node re-attests and fetches a fresh share by resharing ({doc}`privacy-layer`) if unsealing
  fails.
- Sealing raises the cost of running modified code. It does **not** make the share secret from
  a physical attacker; see {doc}`known-limits`.

## Ongoing attestation

- **Every epoch**, peers or the randomness beacon send a fresh nonce. The node answers with an
  AK-signed TPM quote over the policy PCRs and the nonce.
- A node that misses the quote window, or whose quote does not match a published image,
  **rotates out of committees** until it attests again. Its shares are refreshed away from it at
  the next resharing.
- Verifiers check quotes with standard tooling
  ([Keylime](https://keylime.dev), [go-attestation](https://github.com/google/go-attestation),
  [tpm2-tools](https://github.com/tpm2-software/tpm2-tools)).

## Rotation

| Event | Effect |
|---|---|
| Missed quote window | Node leaves active committees; stake remains bonded. |
| Quote for an unpublished image | Node leaves committees; flagged for review. |
| Proven equivocation or share misuse | Stake slashed; EK blacklisted permanently. |
| Node returns and attests | Eligible for the next committee draw. |

## Decision status

<span class="status-decided">Decided</span> Dedicated signed image, read-only root, sealing to
image-controlled PCRs, per-epoch fresh quotes, rotation on a missed window.

<span class="status-open">Open</span> Epoch length; the quote window; whether IMA is needed if
the image has no writable code paths; whether nodes may run as a VM guest with TPM passthrough.

<span class="status-trigger">Would change if</span> measured laptop uptime makes the quote window
too strict to keep committees above threshold.
