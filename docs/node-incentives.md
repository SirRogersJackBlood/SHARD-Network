# Node incentives

How SHARD pays the people who run nodes, especially always-on **Relays** on dedicated
hardware, without paying for things that cannot be checked and without unplanned mints.

:::{note}
This page defines the **mechanism**. Every number (bond size, reward split, tier weight,
issuance cap) is an open parameter, set from Phase 1 measurements and reviewed legally before
any token exists. No token exists today, and nothing here describes earnings or returns.
:::

## Decisions

| Question | Decision |
|---|---|
| What earns rewards | **Availability plus verified work.** A base reward for being attested and online each epoch, plus rewards for work the chain can check. |
| How stake is at risk | **Self-bond plus capped delegation.** Every TPM identity bonds a fixed minimum itself; holders may delegate, up to a cap per node. |
| Dedicated hardware | **A Relay tier earned by measured uptime.** Nodes that prove high uptime over a rolling window take on more duties at a higher reward weight. |
| Where rewards come from | **Fees first, topped up by capped issuance.** Issuance only fills the gap between fees and a budget set before launch, under a hard, declining cap. |

## Roles

| Role | Who | Duties |
|---|---|---|
| **Node** | Any machine that passed {doc}`enrollment <node-hardware>` and holds the minimum self-bond | Answer every epoch's TPM quote; join committees when drawn; store assigned data shards |
| **Relay** | A Node that meets the uptime bar over the rolling window (below) | Everything a Node does, plus forwarding traffic between peers and clients, holding more data shards, and standing by as a replacement committee member |
| **Validator** | A rotating set drawn each epoch from Relays by the randomness beacon, weighted by capped stake | Propose and vote on blocks (CometBFT-style), as decided in {doc}`open-decisions` |

A TPM can prove a machine is real and untampered, but not that it is *dedicated*. That is why
the Relay tier is earned from measured behaviour rather than declared.

## What is measured

Every reward must rest on something the chain can verify. Anything it cannot verify is not
paid.

| Activity | How the chain checks it |
|---|---|
| **Availability** | The node answered this epoch's TPM quote for a published image, with the beacon's fresh nonce, and responded to a minimum share of liveness challenges |
| **Committee work** | Signature shares in key generation, resharing and threshold decryption are on-chain and individually verifiable |
| **Data storage** | Random storage challenges: the node must return a requested RedTail-X chunk with its Merkle path within a deadline |
| **Relaying** | Delivery receipts signed by counterparties that the beacon picks, plus random spot checks. A node cannot choose who vouches for it |
| **Proof work** | Proofs that verify on-chain; invalid proofs earn nothing |

Relay receipts are the weakest of these: two colluding nodes could vouch for each other.
Choosing counterparties at random from the beacon limits this, but the protocol needs review
before the work share pays much for relaying (see *Open* below).

## Rewards each epoch

```{image} diagrams/rewards.svg
:alt: Fees and capped issuance fill the epoch pool, which splits into availability and work shares, then into operator commission and delegator rewards.
:class: diagram
```

**The pool.** Each epoch has a reward budget *B*, fixed in advance from measured operator
costs. Fees collected that epoch, *F*, pay first, after a fixed share φ is burned
({doc}`token`). Issuance covers any gap, up to that epoch's cap *C* and the remaining
issuance headroom under the maximum supply:

```text
issuance  = min( max(0, B − (1 − φ) · F), C, headroom )
pool      = (1 − φ) · F + issuance
```

When fees exceed the budget, issuance is zero. Unused cap is not carried forward, so there is
never a reserve of unissued tokens waiting for a crisis.

**The split.** A share α of the pool pays availability, and the rest pays verified work:

```text
availability_i = α · pool · w_i / Σ w_j          (over nodes available this epoch)
work_i         = (1 − α) · pool · u_i / Σ u_j    (u = verified work units, by cost table)

w_i = tier_i × (1 + β · min(delegated_i, cap) / cap)
      tier_i = 1 for a Node, ρ (> 1) for a Relay
      β ≤ 1, so delegation can at most double a node's availability weight
```

The availability weight is mostly per **identity**, not per unit of capital: one real computer
counts as one, and delegation can only add a bounded amount. This keeps committees spread
across many machines, which is what the security model needs ({doc}`threat-model`).

**Work units** come from a cost table (for example: one storage challenge passed, one committee
signature share, one verified relay receipt), set by governance and published with each
release.

**Commission.** Each operator sets a commission *c* within protocol bounds when bonding. It can
only change slowly (a maximum change per period), so delegators are not surprised. The node
keeps *c* of its reward plus everything earned on its own bond; delegators share the rest pro
rata.

## Relay tier

| Rule | Draft |
|---|---|
| Qualify | Uptime ≥ *U* over the last *W* epochs (for example 95% over 30 days), a valid quote every epoch, no slashing in the window |
| Keep it | Measured continuously; falling below *U* drops the node back to Node tier at the next epoch |
| Duties | Higher relay bandwidth, more data shards, tighter challenge deadlines, eligibility for validator rotation |
| Reward | Availability weight ρ instead of 1, plus the extra work it does |
| Penalty for dropping out | None beyond losing the tier: laptops sleep and networks fail. Only provable misbehaviour is slashed |

The example values above are placeholders; *U*, *W* and ρ are set from the Phase 1 uptime
study.

## Stake and slashing

- **Minimum self-bond** per TPM identity (draft: 10,000 SHRD, see {doc}`token`). It is the price of an identity, so it must be large
  enough that buying many TPMs and bonding them all is expensive, but small enough that an
  ordinary person can run one laptop.
- **Delegation cap** per node. Delegation beyond the cap earns nothing extra, so delegators
  have a reason to spread out.
- **Unbonding delay** longer than the resharing period, so a node cannot misbehave and leave
  before evidence lands.

| Offence | Evidence | Penalty |
|---|---|---|
| Equivocation (two conflicting votes or signature shares) | Both signed messages | Large slash of bond and delegation; EK blacklisted permanently |
| Running an unpublished image while claiming a published one | Quote mismatch with a published image | Slash; EK blacklisted |
| Repeatedly failing storage challenges | On-chain challenge record | Lose work rewards; small slash after repeated failures |
| Downtime | Missed quotes or liveness | No reward for that epoch; may lose Relay tier. **No slash** |

Delegators share slashing in proportion to their stake, so they have a reason to choose careful
operators. Whether slashed funds are burned or go to an insurance pool is open.

## Gaming and how it is limited

| Attempt | Limit |
|---|---|
| Many fake nodes | One identity per vendor-certified TPM ({doc}`node-hardware`) plus a minimum bond each |
| Colluding relays vouching for each other | Counterparties picked by the beacon; spot checks; relay work weighted low until the receipt protocol is reviewed |
| Claiming storage without storing | Unpredictable Merkle challenges with deadlines |
| Faking uptime | Each quote must include the beacon's fresh nonce, so answers cannot be prepared in advance; relayed quotes are covered in {doc}`known-limits` |
| Buying influence with delegation | Delegation adds at most β to a node's weight, and nothing above the cap |

## Decision status

<span class="status-decided">Decided</span> Rewards for availability plus verified work; a
minimum self-bond per TPM identity with capped delegation; a Relay tier earned only from
measured uptime; fees first with issuance limited to filling the gap, under a hard cap that
can only be lowered.

<span class="status-open">Open</span> Every parameter: budget *B*, issuance cap schedule *C*
({doc}`token`), α, β, ρ, *U*, *W*, the minimum bond, the delegation cap, commission
bounds, slash sizes, the work cost table, the relay-receipt protocol, validator set size, and
whether slashed funds are burned or pooled.

<span class="status-trigger">Would change if</span> Phase 1 shows relay receipts can be gamed
cheaply (relaying would then be paid only through the Relay tier, not per receipt), laptop
uptime is too low for a meaningful Relay bar, or the measured operator costs cannot be met
within the issuance cap.
