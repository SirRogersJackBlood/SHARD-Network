// Supply-policy simulator page. All numbers come from economics-model.js, the same module the
// Node tests check (tools/economics/).
import {
  CACHE_TIERS, CAP_DECLINE, cacheExample, DEFAULTS, GENESIS_SUPPLY, HEADROOM, MAX_SUPPLY, POLICIES, SCENARIOS, compare, findings, simulate,
} from "./economics-model.js";

// The three candidate rules take categorical slots 1-3 (dark steps), validated all-pairs on the
// page surface #0E2430. No fourth hue passes all-pairs, so the old flat-burn draft is drawn as a
// grey dashed baseline (5.5:1 on the surface) instead of a fourth color.
const COLORS = { flat: "#9a988f", surplus: "#d95926", glacier: "#199e70", hybrid: "#3987e5" };
const DASHED = new Set(["flat"]);
const ORDER = ["flat", "surplus", "glacier", "hybrid"];
const scenarioParams = (sc) => Object.fromEntries(Object.entries(sc).filter(([k]) => k !== "label"));
const keyEl = (k) => {
  const key = el("span", { class: DASHED.has(k) ? "key key-dash" : "key" });
  key.style.setProperty("--c", COLORS[k]);
  return key;
};
const SURFACE = "#0E2430";
const SVGNS = "http://www.w3.org/2000/svg";

const fmtM = (x) => `${(x / 1e6).toLocaleString("en-US", { minimumFractionDigits: 1, maximumFractionDigits: 1 })}M`;
const fmtPct = (x) => `${(100 * x).toFixed(1)}%`;
const axisM = (x) => (x >= 1e9 ? `${(x / 1e9).toFixed(x % 1e9 ? 1 : 0)}B` : `${Math.round(x / 1e6)}M`);
const axisPct = (x) => `${Math.round(100 * x)}%`;

const SLIDERS = [
  { key: "fees_y1", label: "Fees in year 1", min: 0.5e6, max: 20e6, step: 0.5e6, fmt: fmtM },
  { key: "fees_mature", label: "Fees when mature", min: 5e6, max: 300e6, step: 5e6, fmt: (v) => `${fmtM(v)}/yr` },
  { key: "adoption", label: "Adoption speed", min: 0.2, max: 1.5, step: 0.05, fmt: (v) => (v < 0.5 ? "Slow" : v < 0.9 ? "Medium" : "Fast") },
  { key: "budget", label: "Reward budget", min: 10e6, max: 100e6, step: 5e6, fmt: (v) => `${fmtM(v)}/yr` },
  { key: "lock_target", label: "Locked-share target", min: 0.2, max: 0.7, step: 0.05, fmt: fmtPct },
  { key: "budget_speed", label: "Thermostat speed", min: 0, max: 0.1, step: 0.005, fmt: (v) => (v === 0 ? "Off" : v.toFixed(3)) },
  { key: "target_ramp_years", label: "Target ramp", min: 0, max: 5, step: 0.5, fmt: (v) => (v === 0 ? "None" : `${v} years`) },
  { key: "cycle_depth", label: "Downturn depth", min: 0, max: 0.8, step: 0.05, fmt: (v) => (v === 0 ? "None" : `−${Math.round(100 * v)}%`) },
  { key: "treasury_share", label: "Treasury share of fees", min: 0, max: 0.2, step: 0.01, fmt: (v) => `${Math.round(100 * v)}%` },
];

let params = { ...SCENARIOS.steady };
const get = (k) => params[k] ?? DEFAULTS[k];

function el(tag, attrs = {}, text) {
  const node = tag.startsWith("svg:") ? document.createElementNS(SVGNS, tag.slice(4)) : document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, v);
  if (text != null) node.textContent = text;
  return node;
}

// ---------- Findings (default assumptions, fixed) ----------

function fillFindings() {
  const f = Object.fromEntries(Object.entries(SCENARIOS).map(([k, sc]) => [k, findings(sc)]));
  const set = (id, v) => { document.getElementById(id).textContent = v; };
  set("f1-num", fmtM(f.steady.burned_while_issuing.flat));
  set("f1-burn", fmtM(f.steady.burned_while_issuing.flat));
  const saved = f.steady.issued.surplus - f.steady.issued.glacier;
  const minted = (params) => simulate(params, "glacier").months.reduce((a, r) => a + r.issued, 0);
  const fast = minted({ ...SCENARIOS.steady, budget_speed: 0.05, target_ramp_years: 0, budget_floor: 0.25 }) - f.steady.issued.surplus;
  set("f2-num", `${saved >= 0 ? "−" : "+"}${fmtM(Math.abs(saved))}`);
  set("f2-saved", fmtM(saved));
  set("f2-lock", fmtPct(f.steady.lock_share.glacier));
  set("f2-fast", fmtM(fast));
  const century = (k) => simulate({ ...SCENARIOS.boom, years: 100 }, k).months.at(-1).supply;
  set("f3-num", fmtM(century("flat")));
  set("f3-flat10", fmtM(f.boom.supply.flat));
  set("f3-flat100", fmtM(century("flat")));
  set("f3-two100", fmtM(century("glacier")));
  set("f3-lock", fmtPct(f.boom.lock_share.glacier));
  set("f4-num", fmtM(f.steady.treasury.surplus));
  set("f4-quiet", fmtM(f.quiet.treasury.surplus));
  set("f4-steady", fmtM(f.steady.treasury.surplus));
  set("f4-boom", fmtM(f.boom.treasury.surplus));
  const bust = f.bust;
  const lastMint = (k) => {
    const months = simulate({ ...SCENARIOS.bust, years: 100 }, k).months;
    for (let i = months.length - 1; i >= 0; i--) if (months[i].issued > 1) return months[i].month / 12;
    return 0;
  };
  set("f5-num", `−${fmtM(bust.issued.surplus - bust.issued.hybrid)}`);
  set("f5-less", fmtM(bust.issued.surplus - bust.issued.hybrid));
  set("f5-hybrid-stop", lastMint("hybrid").toFixed(1));
  set("f5-surplus-stop", lastMint("surplus").toFixed(1));
}

// ---------- Headroom runway (default assumptions, a century) ----------

function fillRunway() {
  const fullCapYear = (share) => (Math.log(1 - share) / Math.log(CAP_DECLINE)).toFixed(1);
  document.getElementById("rw-50").textContent = fullCapYear(0.5);
  document.getElementById("rw-90").textContent = fullCapYear(0.9);
  document.getElementById("rw-99").textContent = fullCapYear(0.99);
  const table = document.getElementById("t-runway");
  const head = el("tr");
  for (const h of ["Demand", "Rule", "Half used", "90% used", "Minting stops", "New SHRD in 100 years", "Supply after 100 years"]) {
    head.append(el("th", { scope: "col", class: h === "Demand" || h === "Rule" ? "" : "num" }, h));
  }
  table.append(el("thead"), el("tbody"));
  table.tHead.append(head);
  const years = 100;
  for (const [sk, sc] of Object.entries(SCENARIOS)) {
    for (const k of ORDER) {
      const run = simulate({ ...sc, years }, k);
      let issued = 0, half = null, ninety = null, last = 0;
      for (const row of run.months) {
        issued += row.issued;
        if (row.issued > 1) last = row.month / 12;
        if (half == null && issued >= 0.5 * HEADROOM) half = row.month / 12;
        if (ninety == null && issued >= 0.9 * HEADROOM) ninety = row.month / 12;
      }
      const when = (y) => (y == null ? "Never" : `Year ${y.toFixed(1)}`);
      const tr = el("tr");
      tr.append(el("td", {}, sc.label));
      const rule = el("td");
      rule.append(keyEl(k), document.createTextNode(POLICIES[k].label));
      tr.append(rule);
      tr.append(el("td", { class: "num" }, when(half)));
      tr.append(el("td", { class: "num" }, when(ninety)));
      tr.append(el("td", { class: "num" }, last >= years - 10 ? "Keeps minting" : `Year ${last.toFixed(1)}`));
      tr.append(el("td", { class: "num" }, fmtM(issued)));
      tr.append(el("td", { class: "num" }, fmtM(run.months.at(-1).supply)));
      table.tBodies[0].append(tr);
    }
  }
}

// ---------- One cache, worked through ----------

let cacheTier = CACHE_TIERS[1];
let cacheRule = "glacier";

function buildCache() {
  const seg = document.getElementById("cache-tiers");
  for (const t of CACHE_TIERS) {
    const b = el("button", { type: "button", role: "radio", "aria-checked": String(t === cacheTier) }, `${t.months} months`);
    b.addEventListener("click", () => {
      cacheTier = t;
      for (const x of seg.children) x.setAttribute("aria-checked", String(x === b));
      renderCache();
    });
    seg.append(b);
  }
  const rule = document.getElementById("cache-rule");
  for (const k of ["glacier", "hybrid", "surplus"]) rule.append(el("option", { value: k }, POLICIES[k].label));
  rule.addEventListener("change", () => { cacheRule = rule.value; renderCache(); });
  const start = document.getElementById("cache-start");
  for (let y = 2; y <= 6; y++) start.append(el("option", { value: String((y - 1) * 12) }, `year ${y}`));
  start.value = "24";
  start.addEventListener("change", renderCache);
  document.getElementById("cache-amount").addEventListener("input", renderCache);
}

function renderCache() {
  const amount = Math.max(1, Math.min(1e7, Number(document.getElementById("cache-amount").value) || 0));
  const start = Number(document.getElementById("cache-start").value);
  const table = document.getElementById("t-cache");
  table.textContent = "";
  const head = el("tr");
  for (const h of ["Demand", `Cache after ${cacheTier.months} months`, "Received", "Your slice of all SHRD", "Slice if left unlocked"]) {
    head.append(el("th", { scope: "col", class: h === "Demand" ? "" : "num" }, h));
  }
  table.append(el("thead"), el("tbody"));
  table.tHead.append(head);
  const n = (x) => x.toLocaleString("en-US", { minimumFractionDigits: 1, maximumFractionDigits: 1 });
  const change = (ratio) => `${ratio >= 1 ? "+" : "−"}${Math.abs(100 * (ratio - 1)).toFixed(1)}%`;
  for (const [k, sc] of Object.entries(SCENARIOS)) {
    const p = { ...params, ...scenarioParams(sc) };
    const r = cacheExample(p, cacheRule, { amount, months: cacheTier.months, weight: cacheTier.weight, start_month: start });
    const tr = el("tr");
    tr.append(el("td", {}, sc.label));
    tr.append(el("td", { class: "num" }, `${n(r.cache)} SHRD`));
    tr.append(el("td", { class: "num" }, `+${n(r.earned)}`));
    tr.append(el("td", { class: "num" }, change(r.share_after / r.share_before)));
    tr.append(el("td", { class: "num" }, change(r.unlocked_share_after / r.share_before)));
    table.tBodies[0].append(tr);
  }
}

// ---------- Controls ----------

function buildControls() {
  const seg = document.getElementById("scenarios");
  for (const [key, sc] of Object.entries(SCENARIOS)) {
    const b = el("button", { type: "button", role: "radio", "data-scenario": key }, sc.label);
    b.addEventListener("click", () => {
      params = { ...params, ...scenarioParams(sc) };
      syncControls();
      render();
    });
    seg.append(b);
  }
  const box = document.getElementById("sliders");
  for (const s of SLIDERS) {
    const id = `s-${s.key}`;
    const label = el("label", { for: id });
    const head = el("span", { class: "slider-head" });
    head.append(el("span", {}, s.label), el("output", { id: `${id}-out`, for: id }));
    const input = el("input", { type: "range", id, min: s.min, max: s.max, step: s.step });
    input.addEventListener("input", () => {
      params = { ...params, [s.key]: Number(input.value) };
      syncControls();
      render();
    });
    label.append(head, input);
    box.append(label);
  }
  document.getElementById("reset").addEventListener("click", () => {
    params = { ...SCENARIOS.steady };
    syncControls();
    render();
  });
  syncControls();
}

function syncControls() {
  for (const s of SLIDERS) {
    const input = document.getElementById(`s-${s.key}`);
    input.value = get(s.key);
    document.getElementById(`s-${s.key}-out`).textContent = s.fmt(get(s.key));
  }
  for (const b of document.querySelectorAll("#scenarios button")) {
    const sc = SCENARIOS[b.dataset.scenario];
    const on = Object.entries(scenarioParams(sc)).every(([k, v]) => get(k) === v);
    b.setAttribute("aria-checked", String(on));
  }
}

// ---------- Charts ----------

function niceTicks(lo, hi, count) {
  const span = hi - lo || 1;
  const raw = span / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw);
  const start = Math.floor(lo / step) * step;
  const ticks = [];
  for (let v = start; v <= hi + step * 1e-9; v += step) ticks.push(v);
  if (ticks.at(-1) < hi) ticks.push(ticks.at(-1) + step);
  return ticks;
}

function drawLegend(card) {
  const legend = card.querySelector(".legend");
  legend.textContent = "";
  for (const k of ORDER) {
    const item = el("span", { class: "legend-item" });
    item.append(keyEl(k), document.createTextNode(POLICIES[k].label));
    legend.append(item);
  }
}

function lineChart(host, { results, field, fmt, axisFmt, domain, refs = [] }) {
  host.textContent = "";
  const W = Math.max(280, host.clientWidth);
  const narrow = W < 560;
  const H = narrow ? 220 : 270;
  const m = { l: 48, r: narrow ? 14 : 118, t: 14, b: 30 };
  const n = results.flat.months.length;
  const values = Object.fromEntries(ORDER.map((k) => [k, results[k].months.map((r) => r[field])]));
  const ticks = niceTicks(domain[0], domain[1], 4);
  const [y0, y1] = [ticks[0], ticks.at(-1)];
  const x = (i) => m.l + ((i + 1) / n) * (W - m.l - m.r);
  const y = (v) => m.t + (1 - (v - y0) / (y1 - y0)) * (H - m.t - m.b);

  const svg = el("svg:svg", { viewBox: `0 0 ${W} ${H}`, width: W, height: H, role: "img", "aria-label": host.dataset.title });
  // Grid and y axis.
  for (const t of ticks) {
    svg.append(el("svg:line", { x1: m.l, x2: W - m.r, y1: y(t), y2: y(t), class: "grid" }));
    svg.append(el("svg:text", { x: m.l - 8, y: y(t) + 4, "text-anchor": "end", class: "axis" }, axisFmt(t)));
  }
  // X axis: years.
  for (let yr = 0; yr <= n / 12; yr += 2) {
    const px = m.l + (yr * 12 / n) * (W - m.l - m.r);
    const label = narrow ? (yr === n / 12 ? `${yr} yrs` : String(yr)) : yr === 0 ? "Start" : `Year ${yr}`;
    const anchor = yr === 0 ? "start" : narrow && yr === n / 12 ? "end" : "middle";
    svg.append(el("svg:text", { x: px, y: H - 8, "text-anchor": anchor, class: "axis" }, label));
  }
  // Reference lines.
  for (const r of refs) {
    svg.append(el("svg:line", { x1: m.l, x2: W - m.r, y1: y(r.value), y2: y(r.value), class: "ref" }));
    const ly = y(r.value) - 6 < 14 ? y(r.value) + 16 : y(r.value) - 6; // below the line near the top
    svg.append(el("svg:text", { x: m.l + 6, y: ly, class: "ref-label" }, r.label));
  }
  // Lines.
  for (const k of ORDER) {
    const d = values[k].map((v, i) => `${i ? "L" : "M"}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join("");
    const attrs = { d, class: "series", stroke: COLORS[k] };
    if (DASHED.has(k)) attrs["stroke-dasharray"] = "6 5";
    svg.append(el("svg:path", attrs));
  }
  // End labels, pushed apart with leader lines when they would collide.
  if (!narrow) {
    const ends = ORDER.map((k) => ({ k, y: y(values[k][n - 1]), v: values[k][n - 1] })).sort((a, b) => a.y - b.y);
    // Push labels apart top-down, then back up if the last one runs past the plot.
    const gap = 38;
    ends.forEach((e, i) => { e.ly = i ? Math.max(e.y, ends[i - 1].ly + gap) : e.y; });
    const over = ends.at(-1).ly - (H - m.b - 18);
    if (over > 0) {
      ends.at(-1).ly -= over;
      for (let i = ends.length - 2; i >= 0; i--) ends[i].ly = Math.min(ends[i].ly, ends[i + 1].ly - gap);
    }
    for (const e of ends) {
      const tx = W - m.r + 14;
      if (Math.abs(e.ly - e.y) > 1) svg.append(el("svg:line", { x1: W - m.r + 4, y1: e.y, x2: tx - 3, y2: e.ly, class: "leader" }));
      svg.append(el("svg:circle", { cx: W - m.r, cy: e.y, r: 4, fill: COLORS[e.k], stroke: SURFACE, "stroke-width": 2 }));
      svg.append(el("svg:text", { x: tx, y: e.ly + 4, class: "end-value" }, fmt(e.v)));
      svg.append(el("svg:text", { x: tx, y: e.ly + 20, class: "end-name" }, POLICIES[e.k].label));
    }
  }
  // Hover / focus layer.
  const cross = el("svg:line", { y1: m.t, y2: H - m.b, class: "cross", visibility: "hidden" });
  const dots = ORDER.map((k) => el("svg:circle", { r: 4, fill: COLORS[k], stroke: SURFACE, "stroke-width": 2, visibility: "hidden" }));
  const hit = el("svg:rect", { x: m.l, y: m.t, width: W - m.l - m.r, height: H - m.t - m.b, fill: "transparent", tabindex: 0, class: "hit" });
  hit.setAttribute("aria-label", `${host.dataset.title}. Use the arrow keys to read values.`);
  svg.append(cross, ...dots, hit);
  host.append(svg);
  const tip = el("div", { class: "tip", role: "status" });
  tip.hidden = true;
  host.append(tip);

  let idx = n - 1;
  const show = (i) => {
    idx = Math.max(0, Math.min(n - 1, i));
    const px = x(idx);
    cross.setAttribute("x1", px); cross.setAttribute("x2", px); cross.setAttribute("visibility", "visible");
    ORDER.forEach((k, j) => {
      dots[j].setAttribute("cx", px); dots[j].setAttribute("cy", y(values[k][idx])); dots[j].setAttribute("visibility", "visible");
    });
    tip.textContent = "";
    const yr = Math.floor(idx / 12) + 1, mo = (idx % 12) + 1;
    tip.append(el("p", { class: "tip-head" }, `Year ${yr}, month ${mo}`));
    for (const k of [...ORDER].sort((a, b) => values[b][idx] - values[a][idx])) {
      const row = el("p", { class: "tip-row" });
      row.append(keyEl(k), el("strong", {}, fmt(values[k][idx])), el("span", {}, POLICIES[k].label));
      tip.append(row);
    }
    tip.hidden = false;
    const left = px + 14 + 200 > W ? px - 214 : px + 14;
    tip.style.left = `${Math.max(0, left)}px`;
    tip.style.top = `${m.t}px`;
  };
  const hide = () => {
    tip.hidden = true;
    cross.setAttribute("visibility", "hidden");
    dots.forEach((d) => d.setAttribute("visibility", "hidden"));
  };
  hit.addEventListener("pointermove", (ev) => {
    const box = svg.getBoundingClientRect();
    const px = ((ev.clientX - box.left) / box.width) * W;
    show(Math.round(((px - m.l) / (W - m.l - m.r)) * n) - 1);
  });
  hit.addEventListener("pointerleave", hide);
  hit.addEventListener("focus", () => show(idx));
  hit.addEventListener("blur", hide);
  hit.addEventListener("keydown", (ev) => {
    const step = ev.shiftKey ? 12 : 1;
    if (ev.key === "ArrowRight") { show(idx + step); ev.preventDefault(); }
    if (ev.key === "ArrowLeft") { show(idx - step); ev.preventDefault(); }
  });
}

function yearTable(table, results, field, fmt) {
  table.textContent = "";
  const head = el("tr");
  head.append(el("th", { scope: "col" }, "Year"));
  for (const k of ORDER) head.append(el("th", { scope: "col", class: "num" }, POLICIES[k].label));
  table.append(el("thead"), el("tbody"));
  table.tHead.append(head);
  results.flat.years.forEach((_, i) => {
    const tr = el("tr");
    tr.append(el("td", {}, String(i + 1)));
    for (const k of ORDER) tr.append(el("td", { class: "num" }, fmt(results[k].years[i][field])));
    table.tBodies[0].append(tr);
  });
}

function summaryTable(results) {
  const table = document.getElementById("t-summary");
  table.textContent = "";
  const total = (k, f) => results[k].months.reduce((a, r) => a + r[f], 0);
  const last = (k) => results[k].months.at(-1);
  const rows = [
    ["Total supply", (k) => fmtM(last(k).supply)],
    ["New SHRD minted", (k) => fmtM(total(k, "issued"))],
    ["SHRD burned", (k) => fmtM(total(k, "burned"))],
    ["Burned in months that also minted", (k) => fmtM(results[k].months.filter((r) => r.issued > 0).reduce((a, r) => a + r.burned, 0))],
    ["Headroom left", (k) => fmtM(last(k).headroom)],
    ["Share of supply locked", (k) => fmtPct(last(k).lock_share)],
    ["Rewards paid to nodes and caches", (k) => fmtM(total(k, "rewards"))],
    ["Treasury received", (k) => fmtM(total(k, "treasury"))],
    ["Snowpack", (k) => (k === "glacier" || k === "hybrid" ? fmtM(last(k).fund) : "None")],
  ];
  const head = el("tr");
  head.append(el("th", { scope: "col" }, ""));
  for (const k of ORDER) {
    const th = el("th", { scope: "col", class: "num" });
    th.append(keyEl(k), document.createTextNode(POLICIES[k].label));
    head.append(th);
  }
  table.append(el("thead"), el("tbody"));
  table.tHead.append(head);
  for (const [label, f] of rows) {
    const tr = el("tr");
    tr.append(el("th", { scope: "row" }, label));
    for (const k of ORDER) tr.append(el("td", { class: "num" }, f(k)));
    table.tBodies[0].append(tr);
  }
}

function render() {
  // Clear every chart first so the old drawings cannot hold the layout open while measuring.
  for (const host of document.querySelectorAll(".chart")) host.textContent = "";
  const results = compare(params);
  const all = (f) => ORDER.flatMap((k) => results[k].months.map((r) => r[f]));
  const supplyLo = Math.min(...all("supply"), GENESIS_SUPPLY);
  lineChart(document.getElementById("c-supply"), {
    results, field: "supply", fmt: fmtM, axisFmt: axisM,
    domain: [Math.max(0, supplyLo - 50e6), MAX_SUPPLY],
    refs: [{ value: MAX_SUPPLY, label: "Maximum: 1B" }, { value: GENESIS_SUPPLY, label: "Genesis: 600M" }],
  });
  lineChart(document.getElementById("c-lock"), {
    results, field: "lock_share", fmt: fmtPct, axisFmt: axisPct,
    domain: [0, Math.max(0.8, ...all("lock_share"))],
    refs: [{ value: get("lock_target"), label: `Glacier target: ${fmtPct(get("lock_target"))}` }],
  });
  lineChart(document.getElementById("c-headroom"), {
    results, field: "headroom", fmt: fmtM, axisFmt: axisM, domain: [0, HEADROOM],
  });
  yearTable(document.getElementById("t-supply"), results, "supply", fmtM);
  yearTable(document.getElementById("t-lock"), results, "lock_share", fmtPct);
  yearTable(document.getElementById("t-headroom"), results, "headroom", fmtM);
  summaryTable(results);
  renderCache();
}

for (const card of document.querySelectorAll(".chart-card")) drawLegend(card);
fillFindings();
fillRunway();
buildCache();
buildControls();
render();
let resizeTimer;
window.addEventListener("resize", () => { clearTimeout(resizeTimer); resizeTimer = setTimeout(render, 120); });
