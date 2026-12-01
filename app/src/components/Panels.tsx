import type { Network, Node, NodeEvent, Stake } from "../api/types.ts";
import { daysUntil, formatShrd, pct } from "../lib/format.ts";

const STATUS: Record<Node["status"], { label: string; tone: "ok" | "warn" | "bad" | "info" }> = {
  attested: { label: "Attested this epoch", tone: "ok" },
  "missed-quote": { label: "Missed this epoch's quote", tone: "warn" },
  jailed: { label: "Jailed", tone: "bad" },
  unbonding: { label: "Unbonding", tone: "info" },
};

export function StatusPanel({ node, network }: { node: Node; network: Network }) {
  const s = STATUS[node.status];
  return (
    <section className="panel">
      <h3>Status</h3>
      <p className={`status status-${s.tone}`}><span aria-hidden="true">{s.tone === "ok" ? "✓" : s.tone === "bad" ? "✕" : "!"}</span> {s.label}</p>
      <dl className="kv">
        <dt>Tier</dt><dd><span className={`pill ${node.tier === "Relay" ? "pill-relay" : ""}`}>{node.tier}</span></dd>
        <dt>Uptime, 30 days</dt><dd>{pct(node.uptime_30d)}</dd>
        <dt>Committees this epoch</dt><dd>{node.committees_this_epoch}</dd>
        <dt>Last quote</dt><dd>epoch {node.attestation.last_quote_epoch} of {network.epoch}</dd>
      </dl>
    </section>
  );
}

export function RelayPanel({ node, network }: { node: Node; network: Network }) {
  const target = network.params.relay_uptime_target;
  const window = network.params.relay_window_epochs;
  const r = node.relay;
  const uptimeFill = Math.min(1, r.uptime_in_window);
  const windowFill = Math.min(1, r.epochs_in_window / window);
  return (
    <section className="panel">
      <h3>Relay tier</h3>
      <p className="muted small">{r.qualified ? "Qualified. Keep uptime above the target to stay a Relay." :
        "Earned by measured uptime. Meet both bars to qualify."}</p>
      <Meter label="Uptime in window" value={uptimeFill} target={target}
        text={`${pct(r.uptime_in_window)} of ${pct(target, 0)} target`} ok={r.uptime_in_window >= target} />
      <Meter label="Window filled" value={windowFill}
        text={`${r.epochs_in_window} of ${window} epochs`} ok={r.epochs_in_window >= window} />
    </section>
  );
}

function Meter({ label, value, target, text, ok }: { label: string; value: number; target?: number; text: string; ok: boolean }) {
  return (
    <div className="meter-row">
      <div className="meter-label"><span>{label}</span><span>{text} {ok ? "✓" : ""}</span></div>
      <div className="meter" role="meter" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(value * 100)}>
        <span className={`meter-fill ${ok ? "is-ok" : ""}`} style={{ width: `${value * 100}%` }} />
        {target !== undefined && <span className="meter-target" style={{ left: `${target * 100}%` }} title={`Target ${pct(target, 0)}`} />}
      </div>
    </div>
  );
}

export function AttestationPanel({ node }: { node: Node }) {
  const a = node.attestation;
  const row = (ok: boolean, good: string, bad: string) => (
    <li className={ok ? "check-ok" : "check-bad"}><span aria-hidden="true">{ok ? "✓" : "✕"}</span>{ok ? good : bad}</li>
  );
  return (
    <section className="panel">
      <h3>Attestation</h3>
      <p className="muted small">{a.vendor} · {a.kind} TPM · firmware {a.firmware}</p>
      <ul className="checks">
        {row(a.ek_chain_verified, "Chip certificate chains to the maker's root", "Chip certificate not verified")}
        {row(!a.roca_weak, "Chip key is not a known-weak (ROCA) key", "Chip key is a known-weak ROCA key")}
        {a.image_match === null ? (
          <li className="check-warn"><span aria-hidden="true">–</span>Image policy not checked on this network (devnet)</li>
        ) : row(a.image_match, "Running a published SHARD image", "Image does not match a published release")}
        {a.tpm_fail_warning && (
          <li className="check-warn"><span aria-hidden="true">!</span>Firmware has the TPM-FAIL timing flaw. Safe here because the
            node uses an RSA attestation key; a firmware update is still recommended.</li>
        )}
      </ul>
    </section>
  );
}

export function StakePanel({ stake, network }: { stake: Stake; network: Network }) {
  const cap = BigInt(network.params.delegation_cap);
  const delegated = BigInt(stake.delegated);
  const capFill = cap > 0n ? Number((delegated * 1000n) / cap) / 1000 : 0;
  return (
    <section className="panel">
      <h3>Stake</h3>
      <dl className="kv">
        <dt>Self-bond</dt><dd>{formatShrd(stake.self_bond)} SHRD</dd>
        <dt>Delegated</dt><dd>{formatShrd(stake.delegated)} SHRD from {stake.delegators} delegators</dd>
        <dt>Commission</dt><dd>{pct(stake.commission, 0)} (max {pct(network.params.commission_max, 0)})</dd>
      </dl>
      <Meter label="Delegation cap used" value={Math.min(1, capFill)}
        text={`${formatShrd(stake.delegated, 0)} of ${formatShrd(network.params.delegation_cap, 0)}`} ok={false} />
      {stake.genesis_bond && (
        <p className="note gold-note">Genesis operator bond: {formatShrd(stake.genesis_bond.amount)} SHRD, locked for{" "}
          {daysUntil(stake.genesis_bond.locked_until)} more days.</p>
      )}
      {stake.unbonding.map((u, i) => (
        <p className="note" key={i}>Unbonding {formatShrd(u.amount)} SHRD, completes in {daysUntil(u.completes_at)} days.</p>
      ))}
    </section>
  );
}

const EVENT_LABEL: Record<NodeEvent["kind"], string> = {
  enrolled: "Enrolled", "missed-quote": "Missed quote", "tier-up": "Became a Relay", "tier-down": "Dropped to Node",
  "challenge-failed": "Challenge failed", slashed: "Slashed", bonded: "Bonded", unbonded: "Unbonding",
};

export function EventsPanel({ events }: { events: NodeEvent[] }) {
  return (
    <section className="panel panel-wide">
      <h3>Recent events</h3>
      {events.length === 0 ? <p className="muted">Nothing to report.</p> : (
        <ol className="events">
          {events.map((e, i) => (
            <li key={i} className={`ev ev-${e.kind}`}>
              <span className="ev-kind">{EVENT_LABEL[e.kind]}</span>
              <span className="ev-detail">{e.detail}{e.amount ? ` (${formatShrd(e.amount)} SHRD)` : ""}</span>
              <span className="ev-when">epoch {e.epoch}</span>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

export function ActionsPanel() {
  const actions = ["Bond more", "Set commission", "Claim rewards", "Unbond"];
  return (
    <section className="panel">
      <h3>Actions</h3>
      <div className="actions">
        {actions.map((a) => <button key={a} disabled title="Opens when the testnet starts">{a}</button>)}
      </div>
      <p className="muted small">These become wallet transactions on the SHARD testnet. The console never asks your
        wallet to sign anything before then.</p>
    </section>
  );
}
