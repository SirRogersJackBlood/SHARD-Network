// A worked cache example: `node tools/economics/cache_example.mjs`.
import { CACHE_TIERS, SCENARIOS, cacheExample } from "../../site/economics-model.js";

const n = (x, d = 1) => x.toLocaleString("en-US", { minimumFractionDigits: d, maximumFractionDigits: d });
for (const start of [24, 0]) {
  console.log(`\n=== Cache locked at the start of year ${start / 12 + 1} (Glacier rule)`);
  for (const [k, sc] of Object.entries(SCENARIOS)) {
    for (const t of CACHE_TIERS) {
      const r = cacheExample(sc, "glacier", { start_month: start, months: t.months, weight: t.weight });
      console.log(`${sc.label.padEnd(7)} ${String(t.months).padStart(2)} mo: 1,000 -> ${n(r.cache)} SHRD (+${n(r.earned)})  supply ${n(r.supply_before / 1e6)}M -> ${n(r.supply_after / 1e6)}M  slice x${n(r.share_after / r.share_before, 4)}  unlocked slice x${n(r.unlocked_share_after / r.share_before, 4)}`);
    }
  }
}
