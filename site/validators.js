// Validator pool: renders data/validators.json. Add ?demo to the URL to preview the layout with
// clearly labelled sample rows. No dependencies.
(() => {
  const $ = (id) => document.getElementById(id);
  const fmt = new Intl.NumberFormat("en-US");
  const demo = new URLSearchParams(location.search).has("demo");

  const sample = () => {
    const vendors = [["Intel PTT", "firmware"], ["AMD fTPM", "firmware"], ["Infineon", "discrete"], ["Nuvoton", "discrete"], ["STMicro", "discrete"]];
    const names = ["alpine-01", "", "ridgeline", "", "cairn-lab", "glacier", "", "summit-node", "", "scree", "", "basecamp"];
    return names.map((name, i) => {
      const [vendor, kind] = vendors[i % vendors.length];
      const uptime = Math.max(71, 99.8 - i * 2.3);
      const relay = uptime >= 95;
      const id = Array.from({ length: 12 }, (_, k) => "0123456789abcdef"[(i * 7 + k * 5 + 3) % 16]).join("");
      return {
        id, operator: name, vendor, kind, tier: relay ? "Relay" : "Node", uptime_30d: +uptime.toFixed(1),
        genesis_bond: relay && i < 2 ? { status: "qualified", locked_until: "lock starts at genesis" } : { status: relay ? "qualifying" : "not eligible yet" },
      };
    });
  };

  const render = (data) => {
    const nodes = demo ? sample() : (data.nodes || []);
    const cohort = data.genesis_bonds?.cohort_size ?? 1000;
    const qualified = nodes.filter((n) => n.genesis_bond?.status === "qualified").length;

    const banner = $("pool-banner");
    if (demo) {
      banner.textContent = "Sample data for a layout preview. These are not real nodes.";
      banner.classList.add("demo");
    } else if (data.status === "not-started") {
      banner.textContent = "The public testnet has not started yet. This list fills in as nodes enroll.";
    } else {
      banner.textContent = data.updated ? `Updated ${data.updated}.` : "";
    }

    $("t-qualified").textContent = fmt.format(qualified);
    $("t-cohort").textContent = fmt.format(cohort);
    $("t-nodes").textContent = fmt.format(nodes.length);
    $("t-relays").textContent = fmt.format(nodes.filter((n) => n.tier === "Relay").length);
    $("t-vendors").textContent = fmt.format(new Set(nodes.map((n) => n.vendor)).size);
    const meter = $("t-meter");
    meter.setAttribute("aria-valuemax", cohort);
    meter.setAttribute("aria-valuenow", qualified);
    $("t-meter-fill").style.width = `${Math.min(100, (qualified / cohort) * 100)}%`;

    const vendorSel = $("f-vendor");
    for (const v of [...new Set(nodes.map((n) => n.vendor))].sort()) {
      vendorSel.add(new Option(v, v));
    }

    const draw = () => {
      const tier = $("f-tier").value;
      const vendor = vendorSel.value;
      const q = $("f-search").value.trim().toLowerCase();
      const shown = nodes.filter((n) =>
        (!tier || n.tier === tier) && (!vendor || n.vendor === vendor) &&
        (!q || n.id.includes(q) || (n.operator || "").toLowerCase().includes(q)));
      const tbody = $("rows");
      tbody.replaceChildren();
      shown.forEach((n, i) => {
        const tr = document.createElement("tr");
        const cell = (text, cls) => {
          const td = document.createElement("td");
          if (cls) td.className = cls;
          td.textContent = text;
          tr.append(td);
          return td;
        };
        cell(String(i + 1), "num");
        cell(n.id, "mono");
        cell(n.operator || "—", n.operator ? "" : "muted");
        cell(`${n.vendor} · ${n.kind}`);
        const t = cell(n.tier);
        t.innerHTML = `<span class="pill ${n.tier === "Relay" ? "pill-relay" : ""}">${n.tier}</span>`;
        const up = cell("", "num");
        up.innerHTML = `<span class="up"><span class="up-bar" style="width:${n.uptime_30d}%"></span></span>${n.uptime_30d.toFixed(1)}%`;
        up.title = `Uptime over the last 30 days: ${n.uptime_30d.toFixed(1)}%`;
        const b = n.genesis_bond || {};
        cell(b.status === "qualified" ? `Qualified · ${b.locked_until || "locked 90 days"}` : (b.status || "—"), b.status === "qualified" ? "gold" : "muted");
        tbody.append(tr);
      });
      const none = nodes.length === 0;
      $("empty").hidden = !none;
      $("nodes").hidden = none;
      document.querySelector(".filters").hidden = none;
    };
    ["f-tier", "f-vendor"].forEach((id) => $(id).addEventListener("change", draw));
    $("f-search").addEventListener("input", draw);
    draw();
  };

  // ?api=http://127.0.0.1:8080 reads the pool from a verifier (for example a local devnet).
  const api = new URLSearchParams(location.search).get("api");
  fetch(api ? `${api.replace(/\/+$/, "")}/v1/pool` : "data/validators.json", { cache: "no-store" })
    .then((r) => (r.ok ? r.json() : Promise.reject(r.status)))
    .then(render)
    .catch(() => render({ status: "not-started", nodes: [] }));
})();
