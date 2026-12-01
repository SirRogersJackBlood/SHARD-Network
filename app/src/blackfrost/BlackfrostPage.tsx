// Blackfrost Reserve: private transfers. Shows the shielded pool's public figures (live from a devnet, or demo
// data) and how deposits, private transfers, withdrawals and viewing keys work.
import { useEffect, useState } from "react";

export interface BlackfrostEpoch {
  epoch: number;
  held: boolean;
  applied: number;
  rejected?: string[];
  withdrawals?: { recipient: string; amount: number }[];
  notes_added: number;
  bundle_manifest_id?: string;
}

export interface CacheTier {
  months: number;
  weight_pct: number;
  index: string; // growth index since launch, "1.000000" at the start
  locked: number;
  caches: number;
}

export interface BlackfrostStats {
  pool: {
    notes: number;
    spent: number;
    queued: number;
    held_epochs: number;
    min_batch: number;
    denominations: number[];
    root: string;
    last_epochs: BlackfrostEpoch[];
    cache_tiers?: CacheTier[];
    cache_rewards?: number;
  };
  epoch: number;
  epoch_ends_at: string;
  scale: number;
  notice?: string;
}

const now = Date.now();
export const DEMO_STATS: BlackfrostStats = {
  pool: {
    notes: 18_432, spent: 7_210, queued: 3, held_epochs: 1, min_batch: 4,
    denominations: [1e9, 10e9, 100e9, 1000e9],
    root: "9f1c27d0e4b85a13c6f0a2d9e7b41f88c30d5a6b2e19f7c4d8a05b3e6f2c1a90",
    last_epochs: [
      { epoch: 4316, held: false, applied: 11, notes_added: 19, withdrawals: [{ recipient: "0x…", amount: 10e9 }], bundle_manifest_id: "963b77723f9b493b0c1d" },
      { epoch: 4317, held: false, applied: 7, notes_added: 12, bundle_manifest_id: "41aa0c9e0e2f7b3d5c6e" },
      { epoch: 4318, held: false, applied: 9, notes_added: 15, withdrawals: [{ recipient: "0x…", amount: 100e9 }, { recipient: "0x…", amount: 1e9 }], bundle_manifest_id: "c07e5d2a9b18f4e6a3d2" },
      { epoch: 4319, held: true, applied: 0, notes_added: 0 },
    ],
    cache_tiers: [
      { months: 3, weight_pct: 100, index: "1.018402", locked: 2_140e9, caches: 61 },
      { months: 6, weight_pct: 125, index: "1.023017", locked: 5_610e9, caches: 142 },
      { months: 8, weight_pct: 140, index: "1.025771", locked: 1_920e9, caches: 37 },
      { months: 14, weight_pct: 175, index: "1.032226", locked: 7_300e9, caches: 88 },
    ],
    cache_rewards: 312e9,
  },
  epoch: 4320,
  epoch_ends_at: new Date(now + 23_000).toISOString(),
  scale: 1e9,
};

const fmt = new Intl.NumberFormat("en-US", { maximumFractionDigits: 3 });
const shrd = (units: number, scale: number) => fmt.format(units / scale);

function useCountdown(iso: string) {
  const [left, setLeft] = useState(() => Math.max(0, new Date(iso).getTime() - Date.now()));
  useEffect(() => {
    const t = setInterval(() => setLeft(Math.max(0, new Date(iso).getTime() - Date.now())), 500);
    return () => clearInterval(t);
  }, [iso]);
  return Math.ceil(left / 1000);
}

export function BlackfrostPage({ api, demo }: { api: string | null; demo: boolean }) {
  const [stats, setStats] = useState<BlackfrostStats | null>(demo ? DEMO_STATS : null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (demo || !api) return;
    let stop = false;
    const load = () =>
      fetch(`${api.replace(/\/+$/, "")}/v1/blackfrost/stats`, { cache: "no-store" })
        .then((r) => (r.ok ? r.json() : Promise.reject(new Error(`HTTP ${r.status}`))))
        .then((s: BlackfrostStats) => { if (!stop) { setStats(s); setError(null); } })
        .catch((e) => !stop && setError(String(e)));
    load();
    const t = setInterval(load, 3000);
    return () => { stop = true; clearInterval(t); };
  }, [api, demo]);

  return (
    <>
      <section className="reserve-hero">
        <p className="kicker">Blackfrost Reserve™ · private transfers</p>
        <h1>Send SHRD without publishing who paid whom</h1>
        <p className="muted">Your coins become encrypted notes in a shared pool. Spending one proves it is yours and
          unspent without saying which note it was. Deposits and withdrawals use fixed amounts and settle together at the
          end of each epoch, so they are hard to match up.</p>
      </section>

      {!demo && api && (
        <p className="banner banner-warn" role="status">Devnet: every transfer now carries a real proof instead of its
          details, but the proof system does not hide everything yet (it is not zero-knowledge). Treat devnet transfers
          as not private.</p>
      )}
      {error && <p className="banner banner-warn" role="alert">Could not load the pool: {error}</p>}

      {!stats ? (
        !api && !demo ? null : <p className="muted">Loading…</p>
      ) : (
        <PoolPanels stats={stats} />
      )}

      <div className="grid">
        <section className="panel">
          <h3>How it works</h3>
          <ol className="steps">
            <li><strong>Deposit a fixed amount.</strong> 1, 10, 100 or 1,000 SHRD becomes a private note. Everyone depositing
              the same amount looks the same.</li>
            <li><strong>Transfer privately.</strong> Inside the pool any amount can move. The chain sees only a proof, the
              spent-note markers and new encrypted notes.</li>
            <li><strong>Withdraw a fixed amount.</strong> Paid to a public address at the end of the epoch, in a shuffled
              batch with everyone else's.</li>
          </ol>
        </section>

        <section className="panel">
          <h3>Viewing keys</h3>
          <p className="muted small">Your wallet can export a read-only <strong>viewing key</strong>. Whoever holds it sees
            the notes sent to you, for example an accountant or tax office, but cannot spend anything.</p>
          <p className="muted small">Privacy by default, disclosure by choice. There is no operator holding your funds, and
            Blackfrost Reserve is not a mixing service.</p>
        </section>

        <section className="panel panel-wide">
          <h3>Your private wallet</h3>
          {demo ? <DemoWallet /> : (
            <>
              <p className="muted small">The browser wallet arrives with the testnet. On a devnet, use the command-line
                wallet: it downloads the whole note feed and works out your balance locally, so the service never learns
                which notes are yours.</p>
              <pre className="code">{`shard-blackfrost new
shard-blackfrost deposit 100
shard-blackfrost address -out my-address.json
shard-blackfrost send 42.5 -to their-address.json
shard-blackfrost withdraw 10 -to 0xYourPublicAddress
shard-blackfrost lock 10 -months 6
shard-blackfrost caches
shard-blackfrost claim
shard-blackfrost viewing-key`}</pre>
            </>
          )}
          <div className="actions">
            {["Deposit", "Send privately", "Withdraw", "Lock a cache", "Export viewing key"].map((a) => (
              <button key={a} disabled title="Opens with the testnet browser wallet">{a}</button>
            ))}
          </div>
        </section>
      </div>
    </>
  );
}

function PoolPanels({ stats }: { stats: BlackfrostStats }) {
  const p = stats.pool;
  const secs = useCountdown(stats.epoch_ends_at);
  const epochs = p.last_epochs ?? []; // tolerate null from older servers
  const denoms = p.denominations ?? [];
  const settled = epochs.filter((e) => !e.held);
  return (
    <>
      <section className="tiles4">
        <div className="tile"><p className="tile-label">Notes in the pool</p><p className="tile-value">{fmt.format(p.notes)}</p>
          <p className="tile-note">Every note ever created: the crowd each spend hides in</p></div>
        <div className="tile"><p className="tile-label">Spent</p><p className="tile-value">{fmt.format(p.spent)}</p>
          <p className="tile-note">Spent-note markers published</p></div>
        <div className="tile"><p className="tile-label">Waiting this epoch</p>
          <p className="tile-value">{p.queued}<span className="tile-of"> / {p.min_batch} min</span></p>
          <p className="tile-note">{p.held_epochs > 0 ? `Held ${p.held_epochs} epoch(s) for a bigger batch` : "Settles together at epoch end"}</p></div>
        <div className="tile"><p className="tile-label">Next settlement</p><p className="tile-value">{secs}s</p>
          <p className="tile-note">Epoch {stats.epoch}</p></div>
      </section>

      <section className="panel panel-wide">
        <h3>Fixed amounts</h3>
        <div className="denoms">
          {denoms.map((d) => <span key={d} className="denom">{shrd(d, stats.scale)} SHRD</span>)}
        </div>
      </section>

      <CachePanel stats={stats} />

      <section className="panel panel-wide">
        <h3>Recent settlements</h3>
        {settled.length === 0 && epochs.length === 0 ? <p className="muted">No epochs settled yet.</p> : (
          <div className="table-wrap">
            <table className="data">
              <thead><tr><th>Epoch</th><th>Result</th><th className="num">Transactions</th><th className="num">New notes</th>
                <th className="num">Withdrawals</th><th>Stored as (RedTail-X)</th></tr></thead>
              <tbody>
                {[...epochs].reverse().map((e) => (
                  <tr key={e.epoch}>
                    <td>{e.epoch}</td>
                    <td>{e.held ? "held for a bigger batch" : "settled"}</td>
                    <td className="num">{e.applied}</td>
                    <td className="num">{e.notes_added}</td>
                    <td className="num">{e.withdrawals?.length ?? 0}</td>
                    <td className="mono">{e.bundle_manifest_id ? `${e.bundle_manifest_id.slice(0, 16)}…` : "–"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}

function CachePanel({ stats }: { stats: BlackfrostStats }) {
  const tiers = stats.pool.cache_tiers ?? [];
  if (tiers.length === 0) return null;
  const growth = (index: string) => {
    const g = (Number(index) - 1) * 100;
    return g === 0 ? "none yet" : `+${g.toFixed(2)}%`;
  };
  return (
    <section className="panel panel-wide">
      <h3>Caches</h3>
      <p className="muted small">Lock one fixed amount for 3, 6, 8 or 14 months. Locked SHRD backs the network and each
        epoch caches share its rewards; longer locks count for more. Each tier's growth index rises as rewards arrive, and
        a cache is worth its share of that growth when it unlocks. The figures below are history, not a forecast.</p>
      <div className="table-wrap">
        <table className="data">
          <thead><tr><th>Lock period</th><th className="num">Weight</th><th className="num">Growth since launch</th>
            <th className="num">Locked now</th><th className="num">Caches</th></tr></thead>
          <tbody>
            {tiers.map((t) => (
              <tr key={t.months}>
                <td>{t.months} months</td>
                <td className="num">{(t.weight_pct / 100).toFixed(2)}×</td>
                <td className="num">{growth(t.index)}</td>
                <td className="num">{shrd(t.locked, stats.scale)} SHRD</td>
                <td className="num">{fmt.format(t.caches)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="muted small">Devnet: cache rewards are a stand-in for the Glacier rule's payouts and are not real
        SHRD. A cache's amount, period and unlock epoch are public; its owner is a one-time tag, not an address.</p>
    </section>
  );
}

function DemoWallet() {
  const notes = [
    { value: "42.5", status: "unspent", epoch: 4318 },
    { value: "10", status: "unspent", epoch: 4302 },
    { value: "100", status: "spent", epoch: 4210 },
  ];
  return (
    <>
      <p className="reserve-balance">52.5 <span>SHRD private balance</span></p>
      <p className="muted small">Plus one cache: 10 SHRD locked for 6 months, now 10.23 SHRD, unlocks in epoch 4,512.</p>
      <div className="table-wrap">
        <table className="data">
          <thead><tr><th className="num">Amount</th><th>Status</th><th>Received in epoch</th></tr></thead>
          <tbody>{notes.map((n, i) => (
            <tr key={i}><td className="num">{n.value} SHRD</td><td>{n.status}</td><td>{n.epoch}</td></tr>
          ))}</tbody>
        </table>
      </div>
    </>
  );
}
