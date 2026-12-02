// Print the private key of the local testnet's funded validator account (node 0).
//   npm run testnet-key
// TESTNET ONLY: this key is generated fresh by chain/scripts/local-testnet.sh and holds no value.
// Never paste it anywhere that holds real funds.
import { readFileSync } from "node:fs";
import { ethers } from "ethers";

const seedFile = process.argv[2] ?? new URL("../../../chain/.testnets/node0/shardd/key_seed.json", import.meta.url);
const seed = JSON.parse(readFileSync(seedFile, "utf8"));
const wallet = ethers.HDNodeWallet.fromPhrase(seed.secret, undefined, "m/44'/60'/0'/0/0");
console.error(`address ${wallet.address} (testnet only)`);
console.log(wallet.privateKey);
