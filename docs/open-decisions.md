# Open decisions

This is a living page. None of these has to be settled before Phase 0 ships. Each row records
the options, the current leaning and the reason, so that the eventual decision can be checked
against the reasoning.

| Decision | Options | Leaning, and why |
|---|---|---|
| **Deployment shape** | (a) Standalone L1 (b) Privacy coprocessor that existing chains call (c) Rollup or appchain on an existing stack | (b) first: Zero Network shut down after concluding a standalone chain was the wrong path ([The Block](https://www.theblock.co/post/402296/zero-network-wind-down)). |
| **Consensus** (if a chain is needed) | CometBFT-style BFT; a committee chosen by stake and TPM identity | BFT with rotating committees, which suits laptop churn. |
| **Execution** | EVM-compatible; CosmWasm-style; a custom VM | EVM if the goal is Ethereum liquidity; Secret itself proposed moving SCRT to Arbitrum ([Secret forum](https://web.archive.org/web/20260820133746/https://forum.scrt.network/t/scrt-is-moving-to-arbitrum/8004)). |
| **Private contract model** | ZK circuits; threshold-FHE contracts; a mix | A mix: ZK for owned state, FHE for shared state ({doc}`privacy-layer`). |
| **Token role** | Gas, staking and slashing collateral, operator rewards, governance | Staking collateral is required, because it backs TPM identities. |
| **Token supply** | Fixed; capped inflation; fee-funded | No unplanned mints: avoid a repeat of Secret's roughly 75% one-time dilution ([RootData](https://www.rootdata.com/news/733391)). |
| **Bridges** | None at launch; one audited canonical bridge; light-client bridge | One bridge with rate limits, since Secret's $4.7M loss came through a bridge ([crypto.news](https://crypto.news/axelar-shuts-down-secret-network-bridge-routes-after-4-7m-exploit/)). |
| **Relationship to E46 / Tessera** | Separate projects; shared libraries; E46 as a settlement chain | Shared libraries only until E46 passes review. |
| **Governance** | On-chain votes; a foundation; a mix | Decide before launch, not after a crisis. |
| **Name** | Keep SHARD / SHRD; pick another | Keep, subject to a trademark and collision check against existing projects before any public launch. |
| **Discrete TPMs** | Equal to firmware TPMs; extra stake; not allowed | Extra stake, because of bus-interposer attacks ({doc}`known-limits`). |
| **ECDAA at launch** | At launch; after launch; never | After launch, once vendor support is measured ({doc}`identity-keys`). |

## The two answers Phase 2 depends on

The **deployment shape** and **execution** rows decide how the token and contracts are planned.
They are expected to be answered at the end of Phase 0, informed by these questions:

- Which existing chains would call SHARD first, and what verification can they afford on-chain
  (proof size, signature size)?
- Does SHARD need its own ordering, or can the host chain order jobs?
- Is Ethereum liquidity the goal, or is the coprocessor chain-agnostic?

## How a row closes

A decision closes when its row is replaced by a link to a spec page section that states the
decision, the alternatives rejected, and what would reopen it.
