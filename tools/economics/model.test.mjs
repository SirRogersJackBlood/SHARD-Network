// Tests for the supply-policy model: `node --test tools/economics/model.test.mjs`.
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  CACHE_TIERS, CAP_DECLINE, CAP_YEAR_1, DEFAULTS, HEADROOM, MAX_SUPPLY, POLICIES, SCENARIOS,
  cacheExample, compare, findings, simulate,
} from "../../site/economics-model.js";

const close = (a, b, tol = 1) => Math.abs(a - b) <= tol;

test("supply never passes the maximum and issuance never passes the cap", () => {
  for (const sc of Object.values(SCENARIOS)) {
    for (const [k, run] of Object.entries(compare(sc))) {
      for (const row of run.months) {
        assert.ok(row.supply <= MAX_SUPPLY + 1, `${k}: supply ${row.supply}`);
        assert.ok(row.headroom >= -1, `${k}: headroom ${row.headroom}`);
        assert.ok(row.lock_share > 0 && row.lock_share <= 1, `${k}: lock ${row.lock_share}`);
      }
      run.years.forEach((y, i) => {
        assert.ok(y.issued <= CAP_YEAR_1 * CAP_DECLINE ** i + 1, `${k} year ${y.year}: issued ${y.issued}`);
      });
      const issued = run.months.reduce((a, r) => a + r.issued, 0);
      assert.ok(issued <= HEADROOM + 1);
    }
  }
});

test("a flat burn while issuance tops up rewards changes nothing but the headroom used", () => {
  // Quiet demand: fees stay below the budget, so issuance fills the gap every month.
  const none = simulate({ ...SCENARIOS.quiet, years: 3, flat_burn: 0 }, "flat");
  const some = simulate({ ...SCENARIOS.quiet, years: 3, flat_burn: 0.2 }, "flat");
  none.months.forEach((row, i) => assert.ok(close(row.supply, some.months[i].supply), `month ${i + 1}`));
  const used = (r) => HEADROOM - r.months.at(-1).headroom;
  const burned = some.months.reduce((a, r) => a + r.burned, 0);
  assert.ok(burned > 0);
  assert.ok(close(used(some) - used(none), burned), "every burned SHRD was minted again");
});

test("the Glacier rule and the hybrid never burn in a month they also issue; the flat burn does", () => {
  for (const sc of Object.values(SCENARIOS)) {
    assert.equal(findings(sc).burned_while_issuing.glacier, 0);
    assert.equal(findings(sc).burned_while_issuing.hybrid, 0);
  }
  assert.ok(findings(SCENARIOS.steady).burned_while_issuing.flat > 1_000_000);
});

test("the Snowpack stays between zero and its cap", () => {
  for (const sc of Object.values(SCENARIOS)) {
    for (const k of ["glacier", "hybrid"]) {
      for (const row of simulate(sc, k).months) {
        assert.ok(row.fund >= -1 && row.fund <= DEFAULTS.fund_cap_years * DEFAULTS.budget + 1, `${k} fund ${row.fund}`);
      }
    }
  }
});

test("option 2 and the Glacier rule fund the treasury; the flat burn does not", () => {
  const f = findings(SCENARIOS.steady);
  assert.equal(f.treasury.flat, 0);
  assert.ok(f.treasury.surplus > 0 && f.treasury.glacier > 0);
});

test("the model has no price input", () => {
  assert.ok(!Object.keys(DEFAULTS).some((k) => /price|usd|value_of/i.test(k)));
});

test("same inputs, same outputs", () => {
  for (const k of Object.keys(POLICIES)) {
    assert.deepEqual(simulate(SCENARIOS.boom, k), simulate(SCENARIOS.boom, k));
  }
});

test("supply stays positive and below the maximum over a century", () => {
  for (const sc of Object.values(SCENARIOS)) {
    for (const cap of [true, false]) {
      for (const k of Object.keys(POLICIES)) {
        for (const row of simulate({ ...sc, years: 100, use_cap: cap }, k).months) {
          assert.ok(row.supply > 0 && row.supply <= MAX_SUPPLY + 1, `${k} cap=${cap}: supply ${row.supply}`);
        }
      }
    }
  }
});

test("the Glacier rule keeps supply from spiralling down over a century", () => {
  // Growth target 0%: a long boom may shrink supply, but not toward nothing.
  const end = simulate({ ...SCENARIOS.boom, years: 100 }, "glacier").months.at(-1).supply;
  assert.ok(end > 0.5 * simulate({ ...SCENARIOS.boom, years: 10 }, "glacier").months.at(-1).supply, `supply ${end}`);
});

test("a cache only grows, longer tiers receive more, and the slice maths is consistent", () => {
  for (const sc of Object.values(SCENARIOS)) {
    let prev = 0;
    for (const t of CACHE_TIERS) {
      const r = cacheExample(sc, "glacier", { months: t.months, weight: t.weight });
      assert.ok(r.cache >= r.amount && r.earned >= prev, `${t.months} months`);
      assert.ok(close(r.share_after, r.cache / r.supply_after, 1e-12));
      prev = r.earned;
    }
  }
});

test("the hybrid never burns, and the Snowpack means it mints no more than surplus to stake", () => {
  for (const sc of Object.values(SCENARIOS)) {
    const f = findings(sc);
    assert.equal(f.burned.hybrid, 0);
    assert.ok(f.issued.hybrid <= f.issued.surplus + 1, `${sc.label}: ${f.issued.hybrid} > ${f.issued.surplus}`);
  }
});

test("through downturns, the Snowpack replaces minting: the hybrid mints less than surplus to stake", () => {
  const f = findings(SCENARIOS.bust);
  assert.ok(f.issued.hybrid < f.issued.surplus - 1_000_000, `${f.issued.hybrid} vs ${f.issued.surplus}`);
});

test("with its draft settings, the Glacier rule mints no more than surplus to stake", () => {
  for (const sc of Object.values(SCENARIOS)) {
    const f = findings(sc);
    assert.ok(f.issued.glacier <= f.issued.surplus + 1, `${sc.label}: ${f.issued.glacier} > ${f.issued.surplus}`);
  }
});

test("the thermostat never pushes the budget below its floor", () => {
  for (const sc of Object.values(SCENARIOS)) {
    for (const row of simulate(sc, "glacier").months) {
      assert.ok(row.budget >= DEFAULTS.budget_floor * DEFAULTS.budget - 1, `budget ${row.budget}`);
    }
  }
});
