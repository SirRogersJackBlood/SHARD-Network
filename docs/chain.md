# The SHARD chain

SHARD is its own layer-1 chain ({doc}`open-decisions`) with EVM execution. Rather than writing
consensus or a virtual machine, it builds on reviewed open-source code: `shardd`, in `chain/` in
the repository, is a fork of `evmd`, the example chain of
[Cosmos EVM](https://github.com/cosmos/evm) (Apache-2.0).

:::{important}
**Local testnet only.** `shardd` runs today as a local network of four validators on one
computer ({doc}`developers`). The SHARD-specific parts below (attested validators, private
transfers, the Glacier rule) are not in the chain yet.
:::

## The stack

| Layer | Component | Version |
|---|---|---|
| Consensus | [CometBFT](https://github.com/cometbft/cometbft) (Byzantine fault tolerant, instant finality) | 0.39.3 |
| Application framework | [Cosmos SDK](https://github.com/cosmos/cosmos-sdk) (staking, bank, governance) | 0.54.3 |
| Execution | [Cosmos EVM](https://github.com/cosmos/evm) (EVM module, JSON-RPC, precompiles) | 0.7.4 |
| EVM engine | [Cosmos fork of go-ethereum](https://github.com/cosmos/go-ethereum) | 1.17.2-cosmos-0 |

Cosmos EVM is not yet at version 1 and warns that its API may still change
([README](https://github.com/cosmos/evm)); the fork pins one release and moves deliberately.

## SHARD's identity

| Setting | Value |
|---|---|
| Binary and home folder | `shardd`, `~/.shardd` |
| Coin | SHRD, 18 decimals, base unit `ashrd`; the same coin pays fees and backs staking |
| EVM chain ID | 731337, unassigned in the [EIP-155 chain registry](https://chainid.network/) when chosen; to be registered before a public testnet |
| Cosmos chain ID | `shard_731337-1` |
| Account prefix | `shard` (`shard1…`, `shardvaloper1…`) |

## How the fork is kept

- **Small, listed changes.** The fork changes SHARD's identity (names, the coin, chain IDs, the
  address prefix), genesis defaults, and the local-testnet tooling, each listed in
  `chain/NOTICE`. Upstream code is otherwise unchanged, so security fixes can be taken by moving
  to a newer release.
- **Licence and credit.** Cosmos EVM's Apache-2.0 licence and notice are kept in `chain/`, and
  every changed file is marked.
- **One coin.** Upstream's example uses separate staking and fee coins; SHARD uses SHRD for both.
- **No SDK inflation.** The Cosmos SDK's mint module is set to mint nothing: SHRD issuance will
  follow the Glacier rule ({doc}`token`), which is not in the chain yet.

## The local testnet

`chain/scripts/local-testnet.sh start` runs four validators as separate processes, with every
port on `127.0.0.1`. Getting there needed fixes to gaps in upstream's local-network tooling,
listed in `chain/NOTICE`:

- the in-process network never filled its pool of ports, so it could not start;
- four validators in one process collide on settings the EVM keeps once per process, so the
  script runs one process per validator instead;
- generated configs need CometBFT's mempool in `app` mode for the EVM mempool, and a
  `client.toml` that names the chain ID.

Measured on a 2017 laptop (Intel Core i7-8550U, Windows): a block about every second, all four
validators signing each block, and the four example contracts deploying and passing their
checks ({doc}`developers`).

## Not in the chain yet

| Piece | Where it is today | Next step |
|---|---|---|
| TPM-attested validators, one per machine | `shard-verifier` devnet ({doc}`node-software`) | A module that admits validators only with a verified enrollment |
| Blackfrost Reserve and caches | `node/blackfrost` devnet ({doc}`private-transfers`, {doc}`caches`) | A module with the pool state, verifying spend proofs |
| Glacier rule rewards | Simulated ({doc}`token`) | Mint and distribution parameters per the Glacier rule |
| Post-quantum node identities | `node/` ({doc}`identity-keys`) | Bound to validator records |
| Epoch randomness beacon | Devnet secret | {doc}`roadmap` |

## Decision status

<span class="status-decided">Decided</span> The SHARD chain is a fork of Cosmos EVM's example
chain, pinned to release 0.7.4, with SHRD as its single 18-decimal coin, EVM chain ID 731337 and
the `shard` address prefix.

<span class="status-open">Open</span> Block time and validator-set size for laptop validators;
how attestation gates the validator set; registering the chain ID; when to move to Cosmos EVM
version 1; the governance model.

<span class="status-trigger">Would change if</span> Cosmos EVM stops being maintained, a release
cannot be audited, or laptop validators cannot keep CometBFT live through normal churn
({doc}`open-decisions`).
