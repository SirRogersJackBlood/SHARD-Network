# SHARD compared with Secret Network and Zero

[Secret Network](https://scrt.network/blog/secret-network-2026-roadmap) was the best-known privacy network.
[Zero](https://www.theblock.co/post/402296/zero-network-wind-down) was an Ethereum layer-2 network that shut down in 2026.
Zero was not a privacy network, but its ending is the clearest recent lesson about the cost of
running your own chain. Every fact about them below links to its source.

## Side by side

| Question | [Secret Network](https://scrt.network) | [Zero](https://www.theblock.co/post/402296/zero-network-wind-down) | SHARD (design) |
|---|---|---|---|
| What is it? | A privacy blockchain using Intel SGX enclaves ([roadmap](https://scrt.network/blog/secret-network-2026-roadmap)) | A gasless Ethereum layer 2 run by the Zerion wallet team ([The Block](https://www.theblock.co/post/402296/zero-network-wind-down)) | A privacy blockchain run on ordinary computers, with no enclave trust |
| Where do the secrets live? | A network-wide seed inside each validator's enclave; extracting it exposes private transactions ([Blockworks](https://blockworks.co/news/secret-network-crypto-transactions-not-so-secret-after-all)) | Not a privacy network | Split into shares across many machines; no machine holds a usable key |
| What if one machine is physically attacked? | Physical attacks on enclaves ([wiretap.fail](https://wiretap.fail), [tee.fail](https://tee.fail)) put the shared secret at risk ([roadmap](https://scrt.network/blog/secret-network-2026-roadmap)) | Not applicable | The attacker gets one share, which is useless alone |
| Who may run a node? | Restricted to governance-approved validators after those attacks ([roadmap](https://scrt.network/blog/secret-network-2026-roadmap)) | Not covered in the sources above | Anyone with a TPM 2.0 computer and stake at risk (planned) |
| What hardware? | Servers with SGX-capable processors ([roadmap](https://scrt.network/blog/secret-network-2026-roadmap)) | Not applicable | Ordinary laptops and desktops |
| Own blockchain? | Yes, a Cosmos chain ([crypto.news](https://crypto.news/secret-network-may-leave-cosmos-for-arbitrum-after-bridge-exploit/)) | Yes; wound down because a standalone chain was the wrong path for the team ([The Block](https://www.theblock.co/post/402296/zero-network-wind-down)) | Yes, its own L1, run by laptop and desktop validators to keep costs low |
| Bridge losses | About $4.7M taken through the Axelar route ([crypto.news](https://crypto.news/axelar-shuts-down-secret-network-bridge-routes-after-4-7m-exploit/)) | Not reported | None at launch, or one audited, rate-limited bridge |
| If the core team leaves | SCRT Labs ended support on 1 September 2026 ([CryptoSlate](https://cryptoslate.com/layer-1-network-dilutes-supply-by-75-overnight-to-fund-survival-after-main-developer-quits/)) | The network was switched off ([CryptoPotato](https://cryptopotato.com/ethereum-layer-2-zero-network-pulls-the-plug-after-just-1-5-years/)) | Open source, reproducible builds, documented design; no single team required |
| Paying for operations | A one-time mint of about 1.079B SCRT, roughly 75% dilution ([RootData](https://www.rootdata.com/news/733391)) | Shut down; the team moved its resources to the Zerion wallet and API ([The Block](https://www.theblock.co/post/402296/zero-network-wind-down)) | Treasury sized before launch; no unplanned mints |
| Ready for quantum computers? | Not addressed in the sources above | Not applicable | Post-quantum signatures and key exchange (FIPS 203, 204, 205) from the start |

## What SHARD does not claim

- **It is not finished.** The rows above describe the SHARD design. Only the hardware-check
  part has been built and tested; see {doc}`rollout`.
- **It is not unbreakable.** If enough share-holders in one group collude at the same time,
  they can use a key. SHARD makes that expensive and short-lived; it cannot make it
  impossible. See {doc}`known-limits`.
- **The [Secret Network](https://scrt.network) team did a great deal right.** It proved that
  private smart contracts were wanted. SHARD's design is a response to the specific problems
  that its own roadmap and the reporting above describe.

See {doc}`why` for the design rules each lesson produced, and {doc}`built-to-last` for how
SHARD tries to avoid the same endings.
