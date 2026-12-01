// How long the 400M issuance headroom lasts under each rule and demand scenario, with and without
// the declining yearly cap: `node tools/economics/runway.mjs [years]`.
import { HEADROOM, POLICIES, SCENARIOS, simulate } from "../../site/economics-model.js";

const years = Number(process.argv[2] ?? 100);
const marks = [0.5, 0.9, 0.99, 1];

function runway(params, policy) {
  const run = simulate({ ...params, years }, policy);
  let issued = 0;
  const when = {};
  let lastIssueMonth = 0;
  for (const row of run.months) {
    issued += row.issued;
    if (row.issued > 1) lastIssueMonth = row.month;
    for (const f of marks) if (when[f] == null && issued >= f * HEADROOM - 1) when[f] = row.month / 12;
  }
  return { when, issued, lastIssue: lastIssueMonth / 12, end: run.months.at(-1) };
}

const yr = (x) => (x == null ? "never".padStart(6) : x.toFixed(1).padStart(6));
for (const cap of [false, true]) {
  console.log(`\n### ${cap ? "WITH the declining yearly cap (as designed)" : "WITHOUT the yearly cap (only the 400M headroom)"} — ${years}-year run`);
  console.log("scenario policy             50%    90%    99%   100%  issued-total  minting-stops  supply-end");
  for (const [sk, sc] of Object.entries(SCENARIOS)) {
    for (const pk of Object.keys(POLICIES)) {
      const r = runway({ ...sc, use_cap: cap }, pk);
      const stop = r.lastIssue >= years - 0.1 ? "still minting" : `year ${r.lastIssue.toFixed(1)}`;
      console.log(`${sc.label.padEnd(8)} ${POLICIES[pk].label.padEnd(17)} ${marks.map((f) => yr(r.when[f])).join(" ")}  ${(r.issued / 1e6).toFixed(1).padStart(10)}M  ${stop.padStart(13)}  ${(r.end.supply / 1e6).toFixed(1).padStart(8)}M`);
    }
  }
}
