# Open decisions

This is a living page. Each open row records the options, the current leaning and the reason,
so that the eventual decision can be checked against the reasoning. Closed decisions move to
the **Decided** section below.

| Decision | Options | Leaning, and why |
|---|---|---|
| **Deployment shape** | Decided: own L1 chain | See [Decided](#decided-shard-runs-its-own-l1-chain) below. |
| **Consensus** | Decided: CometBFT | Through a fork of Cosmos EVM's example chain ({doc}`chain`): reviewed, widely deployed code, and BFT with rotating committees suits laptop churn. Still open: limiting the validator set to TPM-attested, staked nodes. |
| **Execution** | Decided: EVM-compatible | See [Decided](#decided-the-shard-chain-is-evm-compatible) below. Secret itself proposed moving SCRT to Arbitrum, toward Ethereum tooling ([Secret forum](https://web.archive.org/web/20260820133746/https://forum.scrt.network/t/scrt-is-moving-to-arbitrum/8004)). |
| **Proof system** | Decided: Stwo | Chosen on the laptop benchmark in {doc}`zk-layer`; the real spend circuit proves a transfer in about half a second. Stwo 2.3.0 has no hiding mode, so the circuit hides its witness with random padding rows; that design needs external review before transfers count as private. |
| **Private contract model** | ZK circuits; threshold-FHE contracts; a mix | A mix: ZK for owned state, FHE for shared state ({doc}`privacy-layer`). |
| **Token role** | Gas, staking and slashing collateral, operator rewards, governance | Decided: SHRD pays fees, backs stake and funds node rewards ({doc}`token`, {doc}`node-incentives`); use in governance still open. |
| **Token supply** | Fixed; capped inflation; fee-funded | Decided: a hard maximum supply, part of every fee burned, issuance only to fill the reward gap under a cap that can only be lowered ({doc}`token`). Numbers open. No unplanned mints, unlike Secret's roughly 75% one-time dilution ([RootData](https://www.rootdata.com/news/733391)). |
| **Bridges** | None at launch; one audited canonical bridge; light-client bridge | One bridge with rate limits, since Secret's $4.7M loss came through a bridge ([crypto.news](https://crypto.news/axelar-shuts-down-secret-network-bridge-routes-after-4-7m-exploit/)). |
| **Relationship to E46 / Tessera** | Separate projects; shared libraries; E46 as a settlement chain | Shared libraries only until E46 passes review. |
| **Governance** | On-chain votes; a foundation; a mix | Decide before launch, not after a crisis. |
| **Private transfers name** | Decided: Blackfrost Reserve™ | Chosen on 1 December 2026, replacing the working name "Jam", which a Bitcoin JoinMarket wallet already uses ([joinmarket-webui/jam](https://github.com/joinmarket-webui/jam)). Before launch: a trademark search and filing, and wording that never suggests "Reserve" means the project holds funds or backs the token ({doc}`private-transfers`). |
| **Name** | Keep SHARD / SHRD; pick another | Keep, subject to a trademark and collision check against existing projects before any public launch. |
| **Discrete TPMs** | Equal to firmware TPMs; extra stake; not allowed | Extra stake, because of bus-interposer attacks ({doc}`known-limits`). |
| **ECDAA at launch** | At launch; after launch; never | After launch, once vendor support is measured ({doc}`identity-keys`). |

## Decided: SHARD runs its own L1 chain

<span class="status-decided">Decided</span> on 30 November 2026 by the project owner. SHARD will
be its own layer-1 blockchain with a native token, rather than a coprocessor called from an
existing chain.

**Why an L1.**

- **Staking must back TPM identities directly.** One node per TPM, slashing and the permanent
  blacklist are enforced by consensus itself, not by a contract on someone else's chain.
- **Committees and key resharing need their own clock.** Epochs, the randomness beacon and
  resharing are scheduled by the chain, without paying another chain's gas or waiting on its
  block times.
- **Private state lives natively.** STARK proofs are tens to hundreds of kilobytes; storing and
  checking them on SHARD avoids another chain's data costs.
- **One native token for fees and stake**, with no bridged collateral at the heart of security.

**What it costs, and how SHARD keeps the cost down.** Running its own chain is what ended Zero
([The Block](https://www.theblock.co/post/402296/zero-network-wind-down)). SHARD answers that
by: validators that are laptops and desktops rather than data-centre servers; reusing reviewed
consensus code (CometBFT) rather than writing new consensus; open-source standard tooling for
explorer and RPC; one rate-limited, light-client bridge rather than many; and a treasury sized
before launch.

**Alternatives rejected.** A coprocessor called from an existing chain (cheaper to run, but
slashing and committee scheduling would depend on another chain); a rollup or appchain on an
existing stack (inherits that stack's sequencer and upgrade keys).

<span class="status-trigger">Would change if</span> Phase 1 shows laptop validators cannot keep
a BFT chain live through normal churn, or the treasury model cannot fund validators without
unplanned mints. Either would reopen a coprocessor design.

## Decided: the SHARD chain is EVM-compatible

<span class="status-decided">Decided</span> on 30 November 2026 by the project owner. The SHARD
L1 runs an EVM-compatible execution layer (a Cosmos EVM-style module over its BFT consensus).

- **Contracts** are written in Solidity and use standard Ethereum tooling.
- **Wallets** are MetaMask-style (EIP-1193); SHRD uses **18 decimal places**.
- **Privacy features** (shielded transfers, threshold decryption, FHE) are built-in modules
  that contracts call through fixed addresses, so the EVM itself does not change.
- **Two keys per operator:** an EVM address owns the stake and receives rewards; the node's
  post-quantum identity key stays on the machine ({doc}`identity-keys`).

**Alternatives rejected.** CosmWasm (smaller developer and wallet base); a custom VM (every
wallet, SDK and tool would have to be built first).

<span class="status-trigger">Would change if</span> the privacy modules cannot be exposed to
the EVM without weakening their guarantees, or EVM gas accounting cannot price proof
verification and encrypted computation fairly.

## How a row closes

A decision closes when its row is replaced by a link to a spec page section that states the
decision, the alternatives rejected, and what would reopen it.
