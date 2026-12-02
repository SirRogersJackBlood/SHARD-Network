// Deploy the example contracts to a SHARD testnet and use each one.
//   RPC=http://127.0.0.1:8545 PRIVATE_KEY=0x... npm run demo
// Exits non-zero if anything fails, so it doubles as an end-to-end check of the chain's EVM.
import { readFileSync } from "node:fs";
import { ethers } from "ethers";

const rpc = process.env.RPC ?? "http://127.0.0.1:8545";
const key = process.env.PRIVATE_KEY;
if (!key) {
  console.error("set PRIVATE_KEY to a funded testnet key (see docs/developers.md)");
  process.exit(2);
}
const provider = new ethers.JsonRpcProvider(rpc);
const wallet = new ethers.Wallet(key, provider);
const artifact = (name) => JSON.parse(readFileSync(new URL(`../build/${name}.json`, import.meta.url), "utf8"));
const deploy = async (name, ...args) => {
  const { abi, bytecode } = artifact(name);
  const c = await new ethers.ContractFactory(abi, bytecode, wallet).deploy(...args);
  await c.waitForDeployment();
  console.log(`${name.padEnd(11)} deployed at ${await c.getAddress()}`);
  return c;
};
const check = (ok, what) => {
  if (!ok) throw new Error(`check failed: ${what}`);
  console.log(`  ok: ${what}`);
};

const net = await provider.getNetwork();
console.log(`chain id ${net.chainId}, block ${await provider.getBlockNumber()}, account ${wallet.address}`);
console.log(`balance ${ethers.formatEther(await provider.getBalance(wallet.address))} SHRD\n`);

const log = await deploy("SummitLog");
await (await log.sign("First to the summit of the SHARD testnet")).wait();
check((await log.count()) === 1n && (await log.signed(wallet.address)), "signed the summit log");

const escrow = await deploy("RopeEscrow");
const payee = ethers.Wallet.createRandom().address;
const deadline = BigInt((await provider.getBlock("latest")).timestamp + 3600);
await (await escrow.open(payee, deadline, { value: ethers.parseEther("0.5") })).wait();
await (await escrow.release(0)).wait();
check((await provider.getBalance(payee)) === ethers.parseEther("0.5"), "escrow released 0.5 SHRD to the payee");

const vault = await deploy("CacheVault");
await (await vault.lock(0, { value: ethers.parseEther("0.25") })).wait();
await (await vault.withdraw(0)).wait();
check((await vault.cachesOf(wallet.address))[0].withdrawn, "locked and withdrew a 0.25 SHRD cache");
await (await vault.lock(3600, { value: ethers.parseEther("0.1") })).wait();
let refused = false;
try {
  await vault.withdraw.staticCall(1);
} catch {
  refused = true;
}
check(refused, "a cache locked for an hour cannot be withdrawn early");

const token = await deploy("ShardToken", "Cairn Points", "CAIRN", ethers.parseEther("1000000"));
await (await token.transfer(payee, ethers.parseEther("42"))).wait();
check((await token.balanceOf(payee)) === ethers.parseEther("42"), "transferred 42 CAIRN");

console.log("\nall example contracts work on this chain");
