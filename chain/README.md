# shardd: the SHARD chain

A fork of `evmd`, the example chain of [Cosmos EVM](https://github.com/cosmos/evm) v0.7.4
(Apache-2.0): CometBFT consensus, the Cosmos SDK and a full EVM. SHARD's changes are listed in
`NOTICE`; the design is in `docs/chain.md`, and the developer guide in `docs/developers.md`.

Building needs Go and a C compiler, because the EVM's signature code uses cgo. On Linux and
macOS the system compiler works; on Windows install MinGW-w64 gcc, for example
`winget install BrechtSanders.WinLibs.POSIX.UCRT`, then build with `CGO_ENABLED=1`.

```sh
CGO_ENABLED=1 go build -o build/ ./cmd/shardd      # build the node
./build/shardd testnet --help        # local multi-validator testnet commands
```

Local testnet only: there is no public SHARD network yet, and testnet SHRD has no value.
