# Vendor roots

EK root and intermediate certificates for the five allowlisted vendors, one folder per TCG
vendor ID (`AMD`, `IFX`, `INTC`, `NTC`, `STM`), each split into `root/` (self-signed) and
`intermediate/`. `MANIFEST.tsv` lists every file with its SHA-256, expiry and subject.

Never add Microsoft, VMware, Google or software-TPM roots here.

## Source

Imported from Microsoft's **TrustedTpm.cab** (certificates last updated 17 November 2026),
the bundle Windows uses to validate TPM EK certificates:

- Downloaded 2026-11-30 from
  `https://download.microsoft.com/download/D/6/5/D65270B2-EAFD-43FD-B9BA-F65CA00B153E/TrustedTpm.cab`
  (via `https://go.microsoft.com/fwlink/?linkid=2097925`), 3,007,160 bytes.
- Authenticode signature valid, signed by Microsoft Corporation.
- Only files that parse as X.509 certificates were copied; the bundle's `setup.cmd` and
  `setup.ps1` were not run.

## Cross-check

The Intel root (`INTC/root/EKRootPublicKey.cer`, SHA-256 `2e1b3ba7…6d2ae0`) and the
intermediate that issued the first test laptop's EK (`INTC/intermediate/SPTH_EPID_PROD_RK_0.cer`,
SHA-256 `85e611fd…9a6bab`) were also fetched directly from Intel (`upgrades.intel.com` and
`trustedservices.intel.com`, over HTTP and HTTPS). All copies were byte-identical.

The other vendors' certificates come from the Microsoft bundle only.

## Refresh

```powershell
expand TrustedTpm.cab -F:* <empty-dir>
go run ./cmd/import-roots -from <empty-dir> -to roots
```

The import replaces each vendor folder and rewrites `MANIFEST.tsv`; review the diff before
committing.
