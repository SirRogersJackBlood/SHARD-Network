// Compile every contract in contracts/ with solc-js; writes build/<Name>.json (abi, bytecode).
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import solc from "solc";

const dir = new URL("../contracts/", import.meta.url);
const sources = Object.fromEntries(
  readdirSync(dir).filter((f) => f.endsWith(".sol")).map((f) => [f, { content: readFileSync(new URL(f, dir), "utf8") }]),
);
const input = {
  language: "Solidity",
  sources,
  settings: {
    evmVersion: "cancun",
    optimizer: { enabled: true, runs: 200 },
    outputSelection: { "*": { "*": ["abi", "evm.bytecode.object"] } },
  },
};
const out = JSON.parse(solc.compile(JSON.stringify(input)));
const errors = (out.errors ?? []).filter((e) => e.severity === "error");
for (const e of out.errors ?? []) console.error(e.formattedMessage);
if (errors.length) process.exit(1);
const build = new URL("../build/", import.meta.url);
mkdirSync(build, { recursive: true });
for (const [file, contracts] of Object.entries(out.contracts)) {
  for (const [name, c] of Object.entries(contracts)) {
    writeFileSync(new URL(`${name}.json`, build), JSON.stringify({ abi: c.abi, bytecode: "0x" + c.evm.bytecode.object }, null, 2));
    console.log(`compiled ${file}: ${name} (${c.evm.bytecode.object.length / 2} bytes)`);
  }
}
