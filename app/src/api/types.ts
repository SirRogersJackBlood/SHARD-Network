// Mirrors docs/operator-api.md. Amounts are base-unit strings (1 SHRD = 10^18).

export type Amount = string;
export type Address = string;
export type Time = string;

export interface Network {
  chain_id: string;
  epoch: number;
  epoch_seconds: number;
  params: {
    min_self_bond: Amount;
    delegation_cap: Amount;
    relay_uptime_target: number;
    relay_window_epochs: number;
    genesis_bond_lock_days: number;
    commission_max: number;
  };
}

export type NodeStatus = "attested" | "missed-quote" | "jailed" | "unbonding";
export type Tier = "Node" | "Relay";

export interface Node {
  id: string;
  operator: Address;
  name?: string;
  status: NodeStatus;
  tier: Tier;
  attestation: {
    vendor: string;
    kind: "firmware" | "discrete";
    firmware: string;
    ek_chain_verified: boolean;
    roca_weak: boolean;
    tpm_fail_warning: boolean;
    image_match: boolean | null; // null: no image policy on this network (devnet)
    last_quote_epoch: number;
    last_quote_at: Time;
  };
  uptime_30d: number;
  relay: { uptime_in_window: number; epochs_in_window: number; qualified: boolean };
  committees_this_epoch: number;
}

export interface Stake {
  self_bond: Amount;
  delegated: Amount;
  delegators: number;
  commission: number;
  genesis_bond?: { amount: Amount; locked_until: Time };
  unbonding: { amount: Amount; completes_at: Time }[];
}

export interface RewardEpoch {
  epoch: number;
  availability: Amount;
  work: Amount;
  commission_kept: Amount;
}

export type EventKind =
  | "enrolled" | "missed-quote" | "tier-up" | "tier-down" | "challenge-failed" | "slashed" | "bonded" | "unbonded";

export interface NodeEvent {
  epoch: number;
  at: Time;
  kind: EventKind;
  detail: string;
  amount?: Amount;
}

export interface Api {
  network(): Promise<Network>;
  operatorNodes(address: Address): Promise<Node[]>;
  node(id: string): Promise<Node>;
  stake(id: string): Promise<Stake>;
  rewards(id: string, epochs: number): Promise<RewardEpoch[]>;
  events(id: string, limit: number): Promise<NodeEvent[]>;
}
