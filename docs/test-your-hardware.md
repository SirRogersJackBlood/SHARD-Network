# Test your hardware

SHARD nodes are meant to run on ordinary laptops and desktops. Before building the network we
need to know which computers can actually take part. The hardware test answers that in about a
minute, and your report helps decide which machines SHARD supports.

:::{important}
**No network, token or reward exists yet.** This is volunteer testing of a design draft.
:::

## What the test does

It runs the real SHARD enrollment check ({doc}`node-hardware`) against your computer's TPM 2.0
security chip:

1. creates a temporary test key inside the chip;
2. proves that key lives in the same chip as the chip's factory identity;
3. checks the factory identity was issued by a known chip maker (Intel, AMD, Infineon, Nuvoton
   or STMicroelectronics) and is not a known-weak key;
4. creates a post-quantum test identity and has the chip vouch for it;
5. writes a report and says **would enroll** or what failed.

**What it does not do:** it does not change settings, install a service, touch your files, or
send anything anywhere. The temporary key is deleted when it finishes. The report stays on your
computer until you choose to share it.

**What the report contains:** computer maker and model, CPU, operating system, TPM maker and
firmware version, which steps passed, and timings. It does **not** contain your TPM's key or
serial number. A test identity is generated fresh each run and is not linked to you.

## Requirements

- Windows 10/11 or Linux, on a 64-bit Intel/AMD or ARM computer
- TPM 2.0 turned on (most computers from 2016 onward; Windows 11 requires it)
- Administrator rights (Windows) or `sudo` (Linux): the chip only lets administrators use its
  factory identity

## Run it

Each release is published with installers, archives, a `SHA256SUMS` file and a signature over
it. The installers check the signature and the SHA-256 before installing anything, and refuse
the download if either is wrong.

:::{note}
The first public release has not been published yet. When it is, its download location
will be linked here.
:::

**Windows.** Download the release files into one folder, then in PowerShell:

```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1
```

It installs to `%LOCALAPPDATA%\SHARD`, then asks Windows for administrator approval to run the
test. The report is saved as `shard-report.json` in your user folder.

**Linux.** Download the release files into one folder, then:

```sh
sh install.sh
```

It installs to `~/.local/share/shard`, then runs the test with `sudo`. The report is saved as
`~/shard-report.json`.

To install without running, set `SHARD_NO_RUN=1` first.

### Checking a download by hand

```sh
ssh-keygen -Y verify -f signers -I shard-release -n shard-release -s SHA256SUMS.sig < SHA256SUMS
sha256sum -c SHA256SUMS --ignore-missing
```

`signers` holds the one-line SHARD release public key published with the release. On Windows,
run the first line from `cmd.exe` (PowerShell 5.1 alters piped bytes) and check the hash with
`Get-FileHash`.

## Share your result

Open a **Hardware report** issue on the SHARD repository and attach `shard-report.json`.
Reports that say "would NOT enroll" are just as useful as passing ones.

## If it fails

| Message | What it means | What to try |
|---|---|---|
| `open TPM` failed | No TPM 2.0 found, or it is switched off | Turn on TPM / Intel PTT / AMD fTPM in the BIOS or UEFI settings |
| Windows requires administrator rights | The test was not run elevated | Run it again from "Run as administrator", or approve the prompt |
| EK certificate not verified | Your chip's maker certificate is missing or from an unknown issuer | Share the report: this is exactly what we need to learn |
| TPM vendor is on the excluded list | A virtual machine's TPM, not a real chip | Run it on the physical computer |
| EK is a weak Infineon key (ROCA) | Your chip has a known 2017 key-generation flaw | A TPM firmware update from your computer maker may fix it |
| Firmware vulnerable to TPM-FAIL | Your chip's firmware has a known timing flaw | Update the firmware; the test still uses a safe key type |
