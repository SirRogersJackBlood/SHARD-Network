// Demo data that follows docs/operator-api.md. Shown only in demo mode, always labelled.
import type { Api, Network, Node, NodeEvent, RewardEpoch, Stake } from "./types.ts";
import { toBase } from "../lib/format.ts";

export const DEMO_OPERATOR = "0xD3m0000000000000000000000000000000C0DE";
const EPOCH = 4320;
const HOUR = 3_600_000;
const now = Date.now();
const at = (epochsAgo: number) => new Date(now - epochsAgo * HOUR).toISOString();

const network: Network = {
  chain_id: "shard-testnet-demo",
  epoch: EPOCH,
  epoch_seconds: 3600,
  params: {
    min_self_bond: toBase(10_000).toString(),
    delegation_cap: toBase(40_000).toString(),
    relay_uptime_target: 0.95,
    relay_window_epochs: 720,
    genesis_bond_lock_days: 90,
    commission_max: 0.2,
  },
};

const nodes: Node[] = [
  {
    id: "3b9f61a0c2d84e17", operator: DEMO_OPERATOR, name: "alpine-01", status: "attested", tier: "Relay",
    attestation: { vendor: "Intel PTT", kind: "firmware", firmware: "11.8.50", ek_chain_verified: true,
      roca_weak: false, tpm_fail_warning: true, image_match: true, last_quote_epoch: EPOCH, last_quote_at: at(0.2) },
    uptime_30d: 0.983, relay: { uptime_in_window: 0.981, epochs_in_window: 720, qualified: true }, committees_this_epoch: 2,
  },
  {
    id: "a40e7d22f95b6c18", operator: DEMO_OPERATOR, name: "ridgeline", status: "attested", tier: "Node",
    attestation: { vendor: "AMD fTPM", kind: "firmware", firmware: "6.0.0.21", ek_chain_verified: true,
      roca_weak: false, tpm_fail_warning: false, image_match: true, last_quote_epoch: EPOCH, last_quote_at: at(0.6) },
    uptime_30d: 0.912, relay: { uptime_in_window: 0.912, epochs_in_window: 516, qualified: false }, committees_this_epoch: 0,
  },
];

const stakes: Record<string, Stake> = {
  "3b9f61a0c2d84e17": {
    self_bond: toBase(10_000).toString(), delegated: toBase(26_500).toString(), delegators: 14, commission: 0.08,
    genesis_bond: { amount: toBase(10_000).toString(), locked_until: new Date(now + 61 * 86_400_000).toISOString() },
    unbonding: [],
  },
  "a40e7d22f95b6c18": {
    self_bond: toBase(10_000).toString(), delegated: toBase(4_200).toString(), delegators: 3, commission: 0.1,
    unbonding: [{ amount: toBase(1_500).toString(), completes_at: new Date(now + 9 * 86_400_000).toISOString() }],
  },
};

function rewards(id: string, n: number): RewardEpoch[] {
  const relay = id.startsWith("3b9f");
  const out: RewardEpoch[] = [];
  for (let i = n - 1; i >= 0; i--) {
    const e = EPOCH - i;
    const wave = Math.sin(e / 3) * 0.5 + 0.5;
    const offline = !relay && (e % 11 === 0);
    const availability = offline ? 0 : (relay ? 1.9 : 1.0) + wave * 0.25;
    const work = offline ? 0 : (relay ? 1.4 : 0.35) + ((e * 7) % 5) * (relay ? 0.18 : 0.06);
    const total = toBase(availability.toFixed(6)) + toBase(work.toFixed(6));
    const commission = (total * BigInt(relay ? 8 : 10)) / 100n;
    out.push({ epoch: e, availability: toBase(availability.toFixed(6)).toString(), work: toBase(work.toFixed(6)).toString(),
      commission_kept: commission.toString() });
  }
  return out;
}

const events: Record<string, NodeEvent[]> = {
  "3b9f61a0c2d84e17": [
    { epoch: EPOCH - 2, at: at(2), kind: "tier-up", detail: "Qualified as a Relay: 98.1% uptime over 720 epochs" },
    { epoch: EPOCH - 140, at: at(140), kind: "missed-quote", detail: "No quote this epoch (laptop asleep). No penalty." },
    { epoch: EPOCH - 700, at: at(700), kind: "bonded", detail: "Genesis operator bond locked for 90 days", amount: toBase(10_000).toString() },
  ],
  "a40e7d22f95b6c18": [
    { epoch: EPOCH - 11, at: at(11), kind: "missed-quote", detail: "No quote this epoch. No penalty." },
    { epoch: EPOCH - 30, at: at(30), kind: "unbonded", detail: "Delegator started unbonding", amount: toBase(1_500).toString() },
    { epoch: EPOCH - 96, at: at(96), kind: "challenge-failed", detail: "Storage challenge answered late; work reward for that challenge forfeited" },
  ],
};

const delay = <T,>(v: T) => new Promise<T>((r) => setTimeout(() => r(structuredClone(v)), 120));

export const mockApi: Api = {
  network: () => delay(network),
  operatorNodes: (address) => delay(address.toLowerCase() === DEMO_OPERATOR.toLowerCase() ? nodes : []),
  node: (id) => { const n = nodes.find((x) => x.id === id); return n ? delay(n) : Promise.reject(new Error("not found")); },
  stake: (id) => delay(stakes[id]),
  rewards: (id, epochs) => delay(rewards(id, epochs)),
  events: (id, limit) => delay((events[id] ?? []).slice(0, limit)),
};
