# Why SHARD

Two privacy and scaling networks stopped or changed course in 2025 and 2026 for reasons that a
new design can plan for on day one. Each row below turns what happened into a SHARD design rule.
Every claim links to its source.

## Lessons from Secret Network and Zero Network

| What happened | Network | SHARD design rule |
|---|---|---|
| Physical-access attacks on server TEEs ([wiretap.fail](https://wiretap.fail), [tee.fail](https://tee.fail)) forged SGX attestations; Secret's response lists these attacks against its sealed storage and network seed ([Secret 2026 roadmap](https://scrt.network/blog/secret-network-2026-roadmap)). | Secret, late 2025 | No shared master secret in any one node. Hardware gives integrity, never secrecy. |
| Mitigated the hardware attacks by restricting who may run a validator, first permissioned and then semi-permissioned with governance-approved nodes ([Secret 2026 roadmap](https://scrt.network/blog/secret-network-2026-roadmap)). | Secret, v1.22–1.23 | Security must not depend on who hosts the node, so anyone may join. |
| About $4.7M in bridged assets drained through the Axelar–Secret bridge route ([crypto.news](https://crypto.news/axelar-shuts-down-secret-network-bridge-routes-after-4-7m-exploit/)); the team then cited ageing chain code and AI-assisted exploit discovery as reasons to migrate ([crypto.news](https://crypto.news/secret-network-may-leave-cosmos-for-arbitrum-after-bridge-exploit/), [Cointelegraph](https://cointelegraph.com/news/secret-network-cites-ai-exploit-risks-in-proposed-arbitrum-move)). | Secret, mid-2026 | Few bridges, each audited and rate-limited. Assume AI-assisted attackers in the threat model. |
| SCRT Labs said it would end support for the L1 on 1 September 2026 ([CryptoSlate](https://cryptoslate.com/layer-1-network-dilutes-supply-by-75-overnight-to-fund-survival-after-main-developer-quits/), [Secret forum](https://web.archive.org/web/20260820133746/https://forum.scrt.network/t/scrt-is-moving-to-arbitrum/8004)). A CometBFT chain keeps producing blocks only while validators holding more than two-thirds of voting power stay online ([CometBFT docs](https://docs.cosmos.network/cometbft/latest/docs/README)). | Secret | Open source from day one, with no single team as a hard dependency. |
| A one-time mint of about 1.079B SCRT, roughly 75% dilution, to fund continued operation ([RootData](https://www.rootdata.com/news/733391), [CryptoSlate](https://cryptoslate.com/layer-1-network-dilutes-supply-by-75-overnight-to-fund-survival-after-main-developer-quits/)). | Secret, Aug 2026 | Fund node operators without emergency inflation. Size the treasury before launch. |
| Zerion wound down its L2, saying a standalone chain was the wrong path to its goals; block production stopped on 31 July 2026 ([The Block](https://www.theblock.co/post/402296/zero-network-wind-down), [CryptoPotato](https://cryptopotato.com/ethereum-layer-2-zero-network-pulls-the-plug-after-just-1-5-years/)). | Zero (Zerion L2), May–July 2026 | A chain costs money every day. SHARD runs its own L1 only with low-cost laptop validators, reused consensus code and a treasury sized before launch ({doc}`open-decisions`). |

## What SHARD does differently

The common thread is **concentration**: one secret in every enclave, one team behind the code,
one bridge holding the assets, one treasury decision under pressure. SHARD spreads each of these
out:

- **Secrets** are split t-of-n across independent machines ({doc}`privacy-layer`).
- **Hardware** only admits machines; it is never trusted to hide data ({doc}`node-hardware`).
- **Code** is open, small and reproducibly built ({doc}`contributing`).
- **Running costs** stay low: SHARD is its own L1, but validated by laptops, not servers
  ({doc}`open-decisions`).

## Sources

Project events:

- [Ethereum Layer 2 Zero Network to wind down](https://www.theblock.co/post/402296/zero-network-wind-down) · The Block
- [Ethereum Layer 2 Zero Network pulls the plug after just 1.5 years](https://cryptopotato.com/ethereum-layer-2-zero-network-pulls-the-plug-after-just-1-5-years/) · CryptoPotato
- [Secret Network 2026 Roadmap](https://scrt.network/blog/secret-network-2026-roadmap) · SCRT Labs blog (TEE exploits, semi-permissioned model, SGX decoupling)
- [$SCRT is Moving to Arbitrum](https://web.archive.org/web/20260820133746/https://forum.scrt.network/t/scrt-is-moving-to-arbitrum/8004) · Secret forum (archived copy; the forum went offline in late November 2026)
- [Signaling Proposal: Migrate $SCRT to Arbitrum via Snapshot](https://web.archive.org/web/20260811021710/https://forum.scrt.network/t/signaling-proposal-migrate-scrt-to-arbitrum-via-snapshot/8006) · Secret forum (archived copy)
- [Secret Network may leave Cosmos for Arbitrum after bridge exploit](https://crypto.news/secret-network-may-leave-cosmos-for-arbitrum-after-bridge-exploit/) · crypto.news
- [Axelar shuts down Secret Network bridge routes after $4.7M exploit](https://crypto.news/axelar-shuts-down-secret-network-bridge-routes-after-4-7m-exploit/) · crypto.news
- [Secret Network cites AI exploit risks in proposed Arbitrum move](https://cointelegraph.com/news/secret-network-cites-ai-exploit-risks-in-proposed-arbitrum-move) · Cointelegraph
- [Secret Network increased the supply by approximately 1.079 billion SCRT](https://www.rootdata.com/news/733391) · RootData
- [Layer 1 network dilutes supply by 75% overnight to fund survival after main developer quits](https://cryptoslate.com/layer-1-network-dilutes-supply-by-75-overnight-to-fund-survival-after-main-developer-quits/) · CryptoSlate

Attack research:

- [wiretap.fail](https://wiretap.fail) and [tee.fail](https://tee.fail) · physical memory-bus attacks on server TEEs
- [faulTPM: Exposing AMD fTPMs' Deepest Secrets](https://arxiv.org/abs/2304.14717) · Jacob et al., 2023
- [TPM Genie](https://github.com/nccgroup/TPMGenie) · NCC Group, discrete-TPM bus interposer

Standards are listed on {doc}`crypto-register`.
