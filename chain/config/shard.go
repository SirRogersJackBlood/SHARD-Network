// Added for SHARD (see chain/NOTICE): the chain's identity, in one place (docs/chain.md).
package config

import banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

const (
	// AppName is the binary and application name.
	AppName = "shardd"
	// HomeDir is the default node home folder, under the user's home directory.
	HomeDir = ".shardd"
	// BaseDenom is the smallest unit of SHRD: 1 SHRD = 10^18 ashrd. It pays fees and backs stake.
	BaseDenom = "ashrd"
	// DisplayDenom is the unit wallets show.
	DisplayDenom = "shrd"
	// EVMChainID is the EIP-155 chain ID. Devnet value; to be registered before a public testnet.
	EVMChainID uint64 = 731337
	// ChainID is the Cosmos chain ID of the local testnet.
	ChainID = "shard_731337-1"
)

// SHRDMetadata describes SHRD to the bank module and to wallets.
func SHRDMetadata() banktypes.Metadata {
	return banktypes.Metadata{
		Description: "SHRD, the native coin of the SHARD chain",
		Base:        BaseDenom,
		DenomUnits: []*banktypes.DenomUnit{
			{Denom: BaseDenom, Exponent: 0},
			{Denom: DisplayDenom, Exponent: 18},
		},
		Name:    "SHARD",
		Symbol:  "SHRD",
		Display: DisplayDenom,
	}
}
