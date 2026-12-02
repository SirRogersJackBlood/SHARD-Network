# SHARD Solidity examples

Four small, self-contained contracts for the SHARD testnet, plus scripts to compile and try them.
Full guide: `docs/developers.md` (published as the Developers page of the docs).

| Contract | Shows |
|---|---|
| `SummitLog` | Storage, events, mappings, custom errors: a guest book anyone can sign once |
| `RopeEscrow` | Native SHRD payments with a refund deadline |
| `CacheVault` | A public time-lock vault: the on-chain cousin of Blackfrost caches |
| `ShardToken` | A minimal ERC-20 for community tokens |

```sh
npm install
npm run compile
# with chain/scripts/local-testnet.sh running:
PRIVATE_KEY=$(npm run --silent testnet-key) npm run demo
```

Testnet SHRD and tokens have no value. These contracts are teaching examples, not audited code.
