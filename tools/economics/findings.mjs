// Print the model's findings for each demand scenario: `node tools/economics/findings.mjs`.
import { SCENARIOS, POLICIES, findings, compare } from "../../site/economics-model.js";

const M = (x) => (x / 1e6).toFixed(1).padStart(7) + "M";
const P = (x) => (100 * x).toFixed(1).padStart(5) + "%";
for (const [key, sc] of Object.entries(SCENARIOS)) {
  const f = findings(sc);
  const r = compare(sc);
  console.log(`\n== ${sc.label} (fees ${M(sc.fees_y1)} in year 1 -> ${M(sc.fees_mature)} mature)`);
  console.log("policy             supply10   issued   burned  burned-while-issuing  headroom-left  locked  treasury");
  for (const k of Object.keys(POLICIES)) {
    console.log(`${POLICIES[k].label.padEnd(17)} ${M(f.supply[k])} ${M(f.issued[k])} ${M(f.burned[k])} ${M(f.burned_while_issuing[k]).padStart(21)} ${M(f.headroom[k]).padStart(14)} ${P(f.lock_share[k])} ${M(f.treasury[k])}`);
  }
  const yr = (k, y) => r[k].years[y - 1];
  console.log("glacier by year: " + r.glacier.years.map((y, i) => `y${y.year} lock ${P(y.lock_share)} net ${M(y.issued - y.burned)} fund ${M(r.glacier.months[i * 12 + 11].fund)}`).join(" | "));
}
