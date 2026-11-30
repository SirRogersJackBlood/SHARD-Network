// Stacked bars of per-epoch rewards: availability (blue) and verified work (gold).
// Colours validated for the dark surface (#0E2430) with the dataviz palette checker.
import { useId, useState } from "react";
import type { RewardEpoch } from "../api/types.ts";
import { formatShrd, sumBase } from "../lib/format.ts";

const AVAIL = "#3987e5";
const WORK = "#c98500";
const W = 720, H = 220, PAD_L = 56, PAD_R = 12, PAD_T = 12, PAD_B = 28;

export function RewardsChart({ data }: { data: RewardEpoch[] }) {
  const [hover, setHover] = useState<number | null>(null);
  const [table, setTable] = useState(false);
  const titleId = useId();
  if (data.length === 0) return <p className="muted">No rewards yet.</p>;

  const toNum = (s: string) => Number(BigInt(s) / 10n ** 12n) / 1e6; // SHRD as a float, display only
  const totals = data.map((d) => toNum(d.availability) + toNum(d.work));
  const max = Math.max(...totals, 0.000001);
  const niceMax = Math.ceil(max * 1.1 * 2) / 2;
  const plotW = W - PAD_L - PAD_R, plotH = H - PAD_T - PAD_B;
  const step = plotW / data.length;
  const barW = Math.max(4, step - 2); // 2px surface gap between bars
  const y = (v: number) => PAD_T + plotH - (v / niceMax) * plotH;
  const ticks = [0, niceMax / 2, niceMax];

  const sumA = sumBase(data.map((d) => d.availability));
  const sumW = sumBase(data.map((d) => d.work));
  const h = hover !== null ? data[hover] : null;

  return (
    <figure className="chart">
      <figcaption id={titleId} className="chart-head">
        <span>Rewards per epoch, last {data.length} epochs (SHRD)</span>
        <span className="legend" aria-hidden="true">
          <span><i style={{ background: AVAIL }} />Availability</span>
          <span><i style={{ background: WORK }} />Verified work</span>
        </span>
        <button className="link" onClick={() => setTable((t) => !t)} aria-pressed={table}>
          {table ? "Show chart" : "Show table"}
        </button>
      </figcaption>

      {table ? (
        <div className="table-wrap">
          <table className="data">
            <thead><tr><th>Epoch</th><th className="num">Availability</th><th className="num">Work</th><th className="num">Commission kept</th></tr></thead>
            <tbody>
              {[...data].reverse().map((d) => (
                <tr key={d.epoch}><td>{d.epoch}</td><td className="num">{formatShrd(d.availability)}</td>
                  <td className="num">{formatShrd(d.work)}</td><td className="num">{formatShrd(d.commission_kept)}</td></tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="chart-plot" onMouseLeave={() => setHover(null)}>
          <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-labelledby={titleId}>
            {ticks.map((t) => (
              <g key={t}>
                <line x1={PAD_L} x2={W - PAD_R} y1={y(t)} y2={y(t)} className="grid" />
                <text x={PAD_L - 8} y={y(t) + 4} className="axis" textAnchor="end">{t.toFixed(t % 1 ? 1 : 0)}</text>
              </g>
            ))}
            {data.map((d, i) => {
              const a = toNum(d.availability), w = toNum(d.work);
              const x = PAD_L + i * step + 1;
              const ya = y(a), yw = y(a + w);
              const dim = hover !== null && hover !== i;
              return (
                <g key={d.epoch} opacity={dim ? 0.45 : 1}>
                  {a > 0 && <rect x={x} y={ya} width={barW} height={y(0) - ya} fill={AVAIL} />}
                  {w > 0 && <rect x={x} y={yw} width={barW} height={Math.max(0, ya - yw - 2)} rx={2} fill={WORK} />}
                  <rect x={PAD_L + i * step} y={PAD_T} width={step} height={plotH} fill="transparent"
                    onMouseEnter={() => setHover(i)} onFocus={() => setHover(i)} tabIndex={-1} />
                </g>
              );
            })}
            <text x={PAD_L} y={H - 8} className="axis">epoch {data[0].epoch}</text>
            <text x={W - PAD_R} y={H - 8} className="axis" textAnchor="end">epoch {data[data.length - 1].epoch}</text>
          </svg>
          {h && hover !== null && (
            <div className="tooltip" style={{ left: `${((PAD_L + hover * step + step / 2) / W) * 100}%` }}>
              <strong>Epoch {h.epoch}</strong>
              <span><i style={{ background: AVAIL }} />Availability {formatShrd(h.availability)}</span>
              <span><i style={{ background: WORK }} />Work {formatShrd(h.work)}</span>
              {BigInt(h.availability) + BigInt(h.work) === 0n && <em>Offline this epoch: no reward, no penalty</em>}
            </div>
          )}
        </div>
      )}
      <p className="chart-foot">
        Total over these epochs: <strong>{formatShrd(sumA + sumW, 2)}</strong> SHRD
        ({formatShrd(sumA, 2)} availability, {formatShrd(sumW, 2)} work). Demo or testnet units only.
      </p>
    </figure>
  );
}
