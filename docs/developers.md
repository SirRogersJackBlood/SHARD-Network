# Developer dashboard

Everything you need to build on SHARD: the network's settings, a local testnet on your own
machine, example contracts, and ideas worth building.

:::{important}
**Local testnet only.** The SHARD chain runs today as a local network of four validators on one
computer. There is no public testnet yet, so the settings below are for your own machine.
Testnet SHRD has no value.
:::

## The network at a glance

| Setting | Value |
|---|---|
| Execution | Ethereum Virtual Machine: Solidity and Vyper contracts, standard JSON-RPC |
| Consensus | CometBFT ({doc}`chain`) |
| Coin | **SHRD**, 18 decimals; base unit `ashrd` (1 SHRD = 10¹⁸ ashrd) |
| EVM chain ID | **731337** (devnet; to be registered before a public testnet) |
| Cosmos chain ID | `shard_731337-1` |
| Address formats | `0x…` in wallets and contracts; `shard1…` for the same account in Cosmos tools |
| JSON-RPC (EVM) | `http://127.0.0.1:8545` (node 0 of the local testnet) |
| CometBFT RPC | `http://127.0.0.1:26657` |
| REST API | `http://127.0.0.1:1317` |
| Solidity | Compiled for EVM version `cancun` in the examples |

## Run a local testnet

Four validators, each its own process, every port on `127.0.0.1` only. Blocks come about once a
second.

```text
# 1. Build the node (needs Go and a C compiler, see below)
cd chain
CGO_ENABLED=1 go build -o build/ ./cmd/shardd

# 2. Start four validators on this machine
scripts/local-testnet.sh start

# 3. Check it: the EVM answers with chain ID 731337 (0xb28c9)
curl -s -X POST -H "content-type: application/json"   --data '{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]}' http://127.0.0.1:8545

# 4. Stop it when you are done
scripts/local-testnet.sh stop
```

- **A C compiler is required** because the EVM's signature code uses cgo. Linux and macOS have
  one; on Windows install MinGW-w64 gcc, for example
  `winget install BrechtSanders.WinLibs.POSIX.UCRT`. The script needs bash and GNU sed: Git Bash
  on Windows, or any Linux shell.
- **A funded key.** The testnet funds node 0's account with 1,400 test SHRD. Print its private key
  with `npm run testnet-key` in `examples/solidity`. It is created fresh each time the testnet
  starts and is for this testnet only.
- **Logs** are in `chain/.testnets/node*/shardd.log`. Nodes 1 to 3 serve JSON-RPC on ports 8555,
  8565 and 8575.

## Connect a wallet

Add a network in MetaMask (or any EIP-1193 wallet) with these values:

| Field | Value |
|---|---|
| Network name | SHARD local |
| RPC URL | `http://127.0.0.1:8545` |
| Chain ID | `731337` |
| Currency symbol | `SHRD` |

Then import a funded testnet key (see above). Never import a key that holds real funds anywhere.

## Example contracts

Four small contracts in `examples/solidity/contracts`, written to be read top to bottom:

| Contract | What it shows |
|---|---|
| [`SummitLog`](https://github.com/SirRogersJackBlood/SHARD-Network/blob/main/examples/solidity/contracts/SummitLog.sol) | Storage, events, mappings and custom errors: a guest book anyone can sign once |
| [`RopeEscrow`](https://github.com/SirRogersJackBlood/SHARD-Network/blob/main/examples/solidity/contracts/RopeEscrow.sol) | Native SHRD payments with a refund deadline, and checks-effects-interactions |
| [`CacheVault`](https://github.com/SirRogersJackBlood/SHARD-Network/blob/main/examples/solidity/contracts/CacheVault.sol) | A public time-lock vault: the on-chain cousin of {doc}`Blackfrost caches <caches>` |
| [`ShardToken`](https://github.com/SirRogersJackBlood/SHARD-Network/blob/main/examples/solidity/contracts/ShardToken.sol) | A minimal ERC-20 for community tokens |

```solidity
// SummitLog.sol: sign the summit log once, with a short message.
function sign(string calldata message) external {
    if (signed[msg.sender]) revert AlreadySigned();
    uint256 len = bytes(message).length;
    if (len == 0 || len > 140) revert MessageLength();
    signed[msg.sender] = true;
    entries.push(Entry(msg.sender, message, uint64(block.timestamp)));
    emit Signed(msg.sender, entries.length - 1, message);
}
```

Compile and try all four against your local testnet:

```text
cd examples/solidity
npm install
npm run compile
PRIVATE_KEY=$(npm run --silent testnet-key) npm run demo
```

What a run looks like (addresses change every time):

```text
chain id 731337, block 36, account 0x52BE6E713D5FAFF907604B0Fcbe6F4243294Fd1f
balance 1400.0 SHRD

SummitLog   deployed at 0x291fEe63281937ebDD4403521062Ae65cFd36aE4
  ok: signed the summit log
RopeEscrow  deployed at 0xdc9f08b89F8b255E50447e6F2955558a948fD382
  ok: escrow released 0.5 SHRD to the payee
CacheVault  deployed at 0x951023679867aa02243e13C7B158a1f42f760eEd
  ok: locked and withdrew a 0.25 SHRD cache
  ok: a cache locked for an hour cannot be withdrawn early
ShardToken  deployed at 0x86f3305694898DED58f3624CEB4493A2Ee42D0B9
  ok: transferred 42 CAIRN

all example contracts work on this chain
```

These are teaching examples, not audited code.

## Use your usual tools

**Hardhat** (`hardhat.config.js`):

```js
module.exports = {
  solidity: { version: "0.8.28", settings: { evmVersion: "cancun" } },
  networks: {
    shardLocal: { url: "http://127.0.0.1:8545", chainId: 731337, accounts: [process.env.PRIVATE_KEY] },
  },
};
```

**Foundry** (`foundry.toml`):

```toml
[profile.default]
solc_version = "0.8.28"
evm_version = "cancun"

[rpc_endpoints]
shard_local = "http://127.0.0.1:8545"
```

Then `forge create --rpc-url shard_local --private-key $PRIVATE_KEY src/SummitLog.sol:SummitLog`.

**ethers.js**: `new ethers.JsonRpcProvider("http://127.0.0.1:8545")`, exactly as in
`examples/solidity/scripts/demo.mjs`.

## What is different on SHARD

- **Privacy is a protocol feature.** Private transfers and caches ({doc}`private-transfers`,
  {doc}`caches`) run in the protocol with zero-knowledge proofs, not as contracts. Contracts
  will reach them through built-in modules at fixed addresses (not yet available on the local
  testnet).
- **Validators are attested laptops.** Each validator is one TPM-checked machine
  ({doc}`node-hardware`), so the validator set is wide and made of ordinary computers.
- **Post-quantum identities.** Node identities use SLH-DSA ({doc}`identity-keys`). Wallet keys
  are standard Ethereum keys today.

## Ideas worth building

Ideas, not endorsements: build what your community needs.

| Idea | Why it fits SHARD |
|---|---|
| **Summit badges** | Soulbound badges for climbing the testnet: first contract deployed, first escrow, first cache. A natural onboarding trail |
| **Rope teams** | Group savings and shared goals with `CacheVault`-style locks and a vote on release |
| **Guide marketplace** | Pay mentors, auditors or tutors through `RopeEscrow`, with deadlines and refunds |
| **Node operator dashboards** | Tools that read the validator pool and the {doc}`operator API <operator-api>` to help people run attested nodes |
| **Proof-of-climb games** | On-chain games and leaderboards using events like `SummitLog.Signed` |
| **Grant and bounty boards** | Transparent bounties for testnet work: bug reports, docs, translations |
| **Privacy-aware apps** | Apps designed around Blackfrost Reserve: payroll that pays into private notes, receipts with viewing keys |
| **Developer tooling** | Block explorers, faucets, indexers and SDKs for the SHARD chain |

## Community

The public testnet is when the community starts in earnest: open validators, a faucet, builder
calls, bounties and grants from the ecosystem allocation ({doc}`token`). Until then, the place to
start is the [GitHub repository](https://github.com/SirRogersJackBlood/SHARD-Network): issues,
ideas and pull requests are welcome ({doc}`contributing`).
