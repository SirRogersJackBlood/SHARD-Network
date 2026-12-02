// Sweep the Glacier rule's thermostat speed and target ramp: `node tools/economics/tune_glacier.mjs`.
// Compares new SHRD minted and the locked share against the Snowpack hybrid (no thermostat).
import { SCENARIOS, simulate } from "../../site/economics-model.js";

const M = (x) => (x / 1e6).toFixed(1).padStart(6);
const P = (x) => (100 * x).toFixed(1).padStart(5);
const total = (r, f) => r.months.reduce((a, row) => a + row[f], 0);
const at = (r, y) => r.months[y * 12 - 1];
console.log("speed ramp | minted 10y: quiet steady boom  bust | extra vs hybrid (steady) | locked y3/y5/y10 (steady) | locked y10 bust");
for (const speed of [0.05, 0.02, 0.01]) {
  for (const ramp of [0, 2, 3, 4]) {
    const p = { budget_speed: speed, target_ramp_years: ramp };
    const runs = Object.fromEntries(Object.entries(SCENARIOS).map(([k, sc]) => [k, simulate({ ...sc, ...p }, "glacier")]));
    const hybrid = simulate(SCENARIOS.steady, "hybrid");
    const st = runs.steady;
    console.log(`${String(speed).padEnd(5)} ${String(ramp).padStart(3)}  | ${["quiet", "steady", "boom", "bust"].map((k) => M(total(runs[k], "issued"))).join(" ")} | ${M(total(st, "issued") - total(hybrid, "issued")).padStart(24)} | ${[3, 5, 10].map((y) => P(at(st, y).lock_share)).join("/")}            | ${P(at(runs.bust, 10).lock_share)}`);
  }
}
const h = Object.fromEntries(Object.entries(SCENARIOS).map(([k, sc]) => [k, simulate(sc, "hybrid")]));
console.log(`hybrid     | ${["quiet", "steady", "boom", "bust"].map((k) => M(total(h[k], "issued"))).join(" ")} |                        0 | ${[3, 5, 10].map((y) => P(at(h.steady, y).lock_share)).join("/")}`);
