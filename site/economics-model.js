// SHARD supply-policy model. Plain JavaScript with no dependencies, so the same file runs in
// the browser (site/economics.html) and in Node (tools/economics/). It is a model of rules
// under assumed demand, not a forecast, and it has no price input: SHRD is counted in SHRD.
//
// Steps are months. Fixed by the token design (docs/token.md): maximum supply, genesis
// supply, the issuance headroom and the declining issuance cap. Everything else is an
// assumption the reader can change.

export const MAX_SUPPLY = 1_000_000_000;
export const GENESIS_SUPPLY = 600_000_000;
export const HEADROOM = MAX_SUPPLY - GENESIS_SUPPLY;
export const CAP_YEAR_1 = 60_000_000;
export const CAP_DECLINE = 0.85;

/** Demand scenarios: yearly fees grow along an S-curve from `fees_y1` toward `fees_mature`
 *  (both measured at genesis supply; fees scale with supply as it changes). */
export const SCENARIOS = {
  quiet: { label: "Quiet", fees_y1: 1_000_000, fees_mature: 15_000_000, adoption: 0.35, cycle_depth: 0 },
  steady: { label: "Steady", fees_y1: 3_000_000, fees_mature: 60_000_000, adoption: 0.6, cycle_depth: 0 },
  boom: { label: "Boom", fees_y1: 5_000_000, fees_mature: 150_000_000, adoption: 0.9, cycle_depth: 0 },
  // Growth with slumps: every 4 years fees dip to 40% of their trend, then recover.
  bust: { label: "Boom and bust", fees_y1: 5_000_000, fees_mature: 90_000_000, adoption: 0.8, cycle_depth: 0.6 },
};

export const DEFAULTS = {
  years: 10,
  ...SCENARIOS.steady,
  budget: 40_000_000, // yearly reward budget B for nodes and the stake behind them
  use_cap: true, // apply the declining yearly issuance cap (false: only the headroom limits issuance)
  cycle_depth: 0, // downturns: fees dip to (1 - depth) of their trend at the bottom of each cycle
  cycle_years: 4, // length of one boom-and-bust cycle
  treasury_share: 0.1, // protocol fee to the treasury (options 2 and 3)
  flat_burn: 0.2, // the current draft burns this share of every fee (option 1)
  lock_target: 0.5, // Glacier: share of supply the budget steers toward
  target_ramp_years: 2, // Glacier: the target rises from the genesis locked share to lock_target over this many years
  budget_floor: 0.75, // Glacier: the budget never falls below this share of its starting level
  budget_ceiling: 2, // Glacier: nor rises above this multiple of it
  budget_speed: 0.02, // Glacier: budget change per month per unit of lock gap (the thermostat speed)
  budget_step_max: 0.02, // Glacier: largest budget change in one month (2%)
  growth_target: 0, // Glacier: target net supply growth per year
  burn_base: 0, // Glacier: share of surplus burned when growth is exactly on target
  burn_speed: 10, // Glacier: extra burn share per unit of growth above target
  fund_cap_years: 1, // Glacier: Snowpack holds at most this many years of the genesis budget
  burn_floor_from_headroom: 0.5, // Glacier: minimum burn share = this x headroom used
  lock_start: 0.05, // share of supply locked at genesis (operator bonds)
  lock_max: 0.7, // most holders who would ever lock
  lock_half_reward: 0.05, // yearly reward per locked SHRD at which half of them would
  lock_speed: 1 / 8, // monthly move toward that level (locks average about 8 months)
};

export const POLICIES = {
  flat: { label: "Flat 20% burn", note: "Current draft: a fixed share of every fee is burned" },
  surplus: { label: "Surplus to stake", note: "Option 2: no burn; fees beyond the budget go to nodes and caches" },
  glacier: { label: "Glacier rule", note: "Budget steers the lock ratio; surplus is burned or saved in the Snowpack to steer supply growth" },
  hybrid: { label: "Snowpack hybrid", note: "Surplus to stake plus the Snowpack: a fixed budget, no burn; good months fill the Snowpack first" },
};

const clamp = (x, lo, hi) => Math.min(hi, Math.max(lo, x));

/** Yearly fee rate at time t (years): an S-curve between the year-1 and mature levels, dipping
 *  in a repeating cycle when `cycle_depth` is above zero. */
export function feeRate(p, t) {
  const k = p.fees_mature / p.fees_y1 - 1;
  const trend = p.fees_mature / (1 + k * Math.exp(-p.adoption * t));
  const depth = p.cycle_depth ?? 0;
  const years = p.cycle_years ?? 4;
  return trend * (1 - (depth * (1 - Math.cos((2 * Math.PI * t) / years))) / 2);
}

/** Simulate one policy. Returns monthly rows and yearly totals. */
export function simulate(params, policy) {
  const p = { ...DEFAULTS, ...params };
  if (!POLICIES[policy]) throw new Error(`unknown policy ${policy}`);
  let supply = GENESIS_SUPPLY;
  let locked = p.lock_start * supply;
  let headroom = HEADROOM;
  let budget = p.budget; // yearly; only the Glacier rule moves it
  let lastRewardRate = p.budget / locked;
  let fund = 0; // Glacier rule's Snowpack: saved surplus, spent before any new issuance
  const history = [supply];
  const months = [];
  const n = p.years * 12;

  for (let m = 0; m < n; m++) {
    const year = Math.floor(m / 12);
    // Demand is set in genesis-sized SHRD and scales with supply: when burns shrink supply,
    // each SHRD is scarcer and fees in SHRD shrink with it. Without this, a long run would keep
    // burning tokens that no longer exist.
    const fees = (feeRate(p, (m + 0.5) / 12) / 12) * (supply / GENESIS_SUPPLY);
    const capLeft = Math.min(p.use_cap ? (CAP_YEAR_1 * CAP_DECLINE ** year) / 12 : Infinity, headroom);
    const share = locked / supply;
    let treasury = 0, burned = 0, issued = 0, rewards = 0, burnShare = 0, fromFund = 0, toFund = 0;

    if (policy === "flat") {
      burned = p.flat_burn * fees;
      const pool = fees - burned;
      issued = clamp(p.budget / 12 - pool, 0, capLeft);
      rewards = pool + issued;
      burnShare = p.flat_burn;
    } else {
      treasury = p.treasury_share * fees;
      const pool = fees - treasury;
      if (policy === "glacier") {
        const ramp = p.target_ramp_years > 0 ? Math.min(1, (m + 1) / 12 / p.target_ramp_years) : 1;
        const target = p.lock_start + (p.lock_target - p.lock_start) * ramp;
        const step = clamp(p.budget_speed * (target - share) / target, -p.budget_step_max, p.budget_step_max);
        budget = clamp(budget * (1 + step), p.budget_floor * p.budget, p.budget_ceiling * p.budget);
      }
      const target = budget / 12;
      if (policy === "surplus") {
        issued = clamp(target - pool, 0, capLeft);
        rewards = pool + issued; // everything beyond the budget goes to stake too
      } else if (pool < target) {
        // Lean month: the Snowpack pays the shortfall first; issuance only covers what is left.
        fromFund = Math.min(fund, target - pool);
        issued = clamp(target - pool - fromFund, 0, capLeft);
        rewards = pool + fromFund + issued;
      } else {
        // Busy month: the Glacier rule may burn part of the surplus; the rest (all of it, for the
        // hybrid) is saved in the Snowpack, and only overflow beyond its cap goes to stake.
        const surplus = pool - target;
        if (policy === "glacier") {
          const back = Math.max(0, history.length - 13);
          const span = (history.length - 1 - back) / 12 || 1 / 12;
          const growth = (supply / history[back] - 1) / span; // trailing yearly net growth
          // The floor tightens policy as headroom is used, but only while supply is still growing:
          // forcing burns on a shrinking supply would be a deflation spiral.
          const floor = growth > p.growth_target ? p.burn_floor_from_headroom * (1 - headroom / HEADROOM) : 0;
          burnShare = clamp(p.burn_base + p.burn_speed * (growth - p.growth_target), floor, 1);
        }
        burned = burnShare * surplus;
        toFund = clamp(p.fund_cap_years * p.budget - fund, 0, surplus - burned);
        rewards = target + (surplus - burned - toFund);
      }
      fund += toFund - fromFund;
    }

    headroom -= issued;
    supply += issued - burned;
    lastRewardRate = (rewards * 12) / locked;
    const desired = p.lock_max * lastRewardRate / (lastRewardRate + p.lock_half_reward);
    locked += p.lock_speed * (desired * supply - locked);
    locked = clamp(locked, p.lock_start * GENESIS_SUPPLY * 0.5, supply);
    history.push(supply);
    months.push({
      month: m + 1, fees, treasury, burned, issued, rewards, burn_share: burnShare,
      budget: policy === "glacier" ? budget : p.budget,
      supply, locked, lock_share: locked / supply, headroom, fund,
    });
  }

  const years = [];
  for (let y = 0; y < p.years; y++) {
    const rows = months.slice(y * 12, y * 12 + 12);
    const sum = (k) => rows.reduce((a, r) => a + r[k], 0);
    const end = rows[rows.length - 1];
    years.push({
      year: y + 1, fees: sum("fees"), treasury: sum("treasury"), burned: sum("burned"),
      issued: sum("issued"), rewards: sum("rewards"), supply: end.supply,
      lock_share: end.lock_share, headroom: end.headroom,
    });
  }
  return { policy, params: p, months, years };
}

/** Run every policy on the same assumptions. */
export function compare(params) {
  return Object.fromEntries(Object.keys(POLICIES).map((k) => [k, simulate(params, k)]));
}

/** Headline comparisons, computed (never hand-written) so the page text stays true. */
export function findings(params) {
  const r = compare(params);
  const end = (k) => r[k].months[r[k].months.length - 1];
  const total = (k, f) => r[k].months.reduce((a, row) => a + row[f], 0);
  return {
    supply: Object.fromEntries(Object.keys(r).map((k) => [k, end(k).supply])),
    issued: Object.fromEntries(Object.keys(r).map((k) => [k, total(k, "issued")])),
    burned: Object.fromEntries(Object.keys(r).map((k) => [k, total(k, "burned")])),
    lock_share: Object.fromEntries(Object.keys(r).map((k) => [k, end(k).lock_share])),
    headroom: Object.fromEntries(Object.keys(r).map((k) => [k, end(k).headroom])),
    treasury: Object.fromEntries(Object.keys(r).map((k) => [k, total(k, "treasury")])),
    // In months where issuance topped up rewards, how much was burned in the same month.
    burned_while_issuing: Object.fromEntries(Object.keys(r).map((k) => [k,
      r[k].months.filter((row) => row.issued > 0).reduce((a, row) => a + row.burned, 0)])),
  };
}

/** Lock tiers for caches: months locked and reward weight (draft). */
export const CACHE_TIERS = [
  { months: 3, weight: 1.0 },
  { months: 6, weight: 1.25 },
  { months: 8, weight: 1.4 },
  { months: 14, weight: 1.75 },
];

/**
 * One cache, followed month by month inside a simulated run. Each month the stake behind the
 * nodes is paid `rewards`; a cache gets its share by amount and tier weight, relative to the
 * average weight of all locked SHRD, after the node operator's commission. Rewards stay in the
 * cache until it unlocks. Slashing is not modelled. Illustration only, never a forecast.
 */
export function cacheExample(params, policy, {
  amount = 1000, months = 6, start_month = 24, weight = 1.25, avg_weight = 1.25, commission = 0.1,
} = {}) {
  const run = simulate({ ...params, years: Math.ceil((start_month + months) / 12) + 1 }, policy);
  const before = run.months[start_month - 1] ?? { supply: GENESIS_SUPPLY };
  let cache = amount;
  const path = [];
  for (let i = start_month; i < start_month + months; i++) {
    const row = run.months[i];
    cache += cache * (row.rewards / row.locked) * (weight / avg_weight) * (1 - commission);
    path.push({ month: i + 1, cache, supply: row.supply });
  }
  const after = run.months[start_month + months - 1];
  return {
    amount, months, weight, cache, earned: cache - amount,
    supply_before: before.supply, supply_after: after.supply,
    share_before: amount / before.supply, share_after: cache / after.supply,
    unlocked_share_after: amount / after.supply, // the same 1,000 SHRD left unlocked
    path,
  };
}
