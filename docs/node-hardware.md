# Node spec: hardware and TPM

A node joins only if its TPM's Endorsement Key (EK) certificate chains to a hardware vendor's
root. That check alone rejects VMware vTPMs, swtpm and cloud vTPMs, because their EK certificates
(when they have one) are issued by the hypervisor or cloud vendor rather than a chip maker.

## Supported hardware

| Requirement | Detail |
|---|---|
| TPM | TPM 2.0 ([TCG TPM 2.0 Library](https://trustedcomputinggroup.org/resources/documents/tpm-library-specification)) with an EK certificate per the [TCG EK Credential Profile](https://trustedcomputinggroup.org/resource/http-trustedcomputinggroup-org-wp-content-uploads-tcg-ek-credential-profile/). Firmware TPMs (Intel PTT, AMD fTPM) are preferred over discrete chips; see {doc}`known-limits`. |
| Firmware | UEFI with Secure Boot available. The SHARD image's signing key is enrolled, or the image is shim-signed. |
| CPU | Any x86-64 laptop or desktop CPU. AES-NI and AVX2 are recommended for throughput, not required for correctness. |
| Memory / disk | To be set from Phase 1 benchmarks. Threshold FHE is expected to dominate. |
| Not required | Server CPUs, SGX, SEV-SNP, TDX or any other enclave. |

## Enrollment flow

```{image} diagrams/enrollment.svg
:alt: Enrollment sequence between the TPM, the node software and the network verifier.
:class: diagram
```

1. **Create the AK.** The node's TPM creates a restricted Attestation Key (AK) that cannot be
   exported.
2. **Prove the AK and EK share a TPM.** The verifier runs `TPM2_MakeCredential` against the EK
   public key and the AK's name; the node can recover the secret with `TPM2_ActivateCredential`
   only if the AK lives in the same TPM as the EK.
3. **Check the EK certificate** against the vendor-root allowlist below.
4. **Bind the post-quantum identity.** The node generates its SLH-DSA identity key
   ({doc}`identity-keys`). A TPM quote whose `qualifyingData` contains the verifier's nonce and
   `SHAKE256(identity public key)` binds the identity to this chip. The node also signs the
   nonce with the identity key, proving it holds the private key.
5. **Register.** Each EK registers exactly one node. An EK that misbehaves is slashed and
   blacklisted permanently.

## Vendor-root allowlist

| Allowed (hardware vendors) | Excluded |
|---|---|
| Infineon | Microsoft (Azure / Hyper-V vTPM roots) |
| Nuvoton | VMware |
| STMicroelectronics | Google (Shielded VM vTPM) |
| Intel PTT (fTPM) | swtpm and other software TPMs |
| AMD fTPM | Self-signed or unknown roots |

Practical notes the implementation must handle:

- **Firmware TPMs often fetch their EK certificate online.** Intel PTT and AMD fTPM
  certificates are commonly retrieved from the vendor's service instead of TPM NV storage. The
  enrollment client must support both and must verify the full chain either way.
- **Microsoft Pluton.** Newer laptops may expose a Pluton-based TPM whose EK chain may be issued
  under a Microsoft root. Excluding "Microsoft" wholesale could reject genuine hardware. The
  allowlist must separate Pluton hardware roots from Azure/Hyper-V virtual roots, verified
  against real devices in Phase 1.
- **The allowlist is data, not code.** It is versioned, signed and changed through governance,
  with each root's certificate hash published.

## Firmware with known flaws

Some TPM firmware has published flaws that leak keys. For example, timing leaks in ECDSA
signing were found in Intel PTT and an STMicroelectronics chip
([TPM-FAIL](https://tpm.fail), 2019; Windows reports affected machines under
[ADV190024](https://msrc.microsoft.com/update-guide/vulnerability/ADV190024)). The first
enrollment prototype run hit exactly this on an unpatched Intel PTT laptop. The verifier must:

- refuse ECC attestation keys on firmware known to leak ECDSA keys, and use RSA-2048 there.
  Because firmware versions cannot be authenticated at enrollment, the devnet verifier refuses
  ECC keys for every Intel PTT and STMicroelectronics TPM, taking the vendor from the EK
  certificate chain rather than from what the TPM reports;
- keep a governed list of vulnerable firmware versions next to the vendor allowlist;
- refuse RSA EKs with the ROCA fingerprint ([CVE-2017-15361](https://nvd.nist.gov/vuln/detail/CVE-2017-15361)): some Infineon chips generated RSA keys whose private key can be computed from the public key;
- record the firmware version in every enrollment so affected nodes can be found later.

## Prototype status

The Phase 1 enrollment prototype lives in `node/`. On the first laptop tested
(Intel PTT, Windows), every step passed when run as administrator: the EK certificate
verified to Intel's EK root, credential activation, the identity-binding quote, proof of
possession and the one-node-per-EK check. As a standard user, credential activation fails
because Windows only lets administrators use the EK. Real nodes run the SHARD Linux image as
root, so this only affects Windows as a data-collection platform.

Vendor roots for the prototype come from Microsoft's signed TrustedTpm bundle; the Intel root
was cross-checked byte-for-byte against Intel's own download. That bundle files an
"AMD Pluton Global Factory" CA under AMD, which suggests at least some Pluton EKs chain to a
chip vendor rather than to Microsoft. This needs confirming on a Pluton laptop.

## Virtual TPM rejection

A virtual TPM cannot present an EK certificate that chains to a chip vendor, so it fails step 3.
This is the only reason vTPMs are rejected; SHARD does not try to detect virtualisation in other
ways, which an owner with root access could defeat.

## Decision status

<span class="status-decided">Decided</span> TPM 2.0 only; vendor-rooted EK required; one node per
EK; permanent blacklist on proven misbehaviour.

<span class="status-open">Open</span> Exact allowlist entries (including Pluton handling);
minimum RAM and disk; whether a discrete TPM needs extra stake because of bus attacks.

<span class="status-trigger">Would change if</span> a vendor root is shown to sign EKs for
non-hardware TPMs, or a vendor's EK keys leak. That root is removed and its nodes re-enrol
under another path or leave.
