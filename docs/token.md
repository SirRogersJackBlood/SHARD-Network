# The SHRD token

**SHRD** is the native token of the SHARD chain. It pays for transactions, backs every node's
stake, and funds node rewards under the rules in {doc}`node-incentives`.

:::{important}
**No SHRD exists.** This page is a design draft. There is no sale, no allocation to anyone and
no listing, and nothing here is an offer or a forecast of value. Every number is open until
Phase 2 modelling and a legal review are complete ({doc}`roadmap`).
:::

## Decisions

| Question | Decision |
|---|---|
| Name | **SHRD**, the token of the SHARD network |
| Supply | **A hard maximum** written into genesis. Every token ever created, at genesis or by issuance, counts toward it |
| Fees | **Split:** a fixed share of each fee is burned and the rest goes to the node reward pool, in the current draft; whether to burn a fixed share is under review |
| Genesis | **Community-heavy, no sale.** Buckets below; percentages open |

## What SHRD is used for

| Use | How |
|---|---|
| **Fees** | Every transaction pays a fee in SHRD, including proof checks and computation on encrypted data |
| **Stake** | Each TPM identity locks a minimum self-bond; holders may delegate up to a cap per node ({doc}`node-incentives`) |
| **Penalties** | Provable misbehaviour is paid for out of that stake (slashing) |
| **Node rewards** | Paid from fees first, then from capped issuance |
| **Governance** | Open: depends on the governance model ({doc}`open-decisions`) |

## Supply

Three numbers define supply, all fixed in the genesis file:

- **M**, the maximum supply: the most SHRD that can ever exist.
- **G**, the genesis supply, allocated in the buckets below.
- **M − G**, the issuance headroom: the only source of new SHRD, used solely to top up node
  rewards when fees fall short.

```text
issuance_e       = min( max(0, B − (1 − φ) · F_e),  C_e,  headroom_e )
headroom_(e+1)   = headroom_e − issuance_e          (starts at M − G)
supply_(e+1)     = supply_e + issuance_e − φ · F_e
```

where *B* is the epoch reward budget, *F* the fees collected, φ the burned share and *C* the
epoch issuance cap ({doc}`node-incentives`).

**Burns never create new room.** The maximum counts tokens *created*, not tokens in
circulation. Burned SHRD is gone for good and does not free headroom for future issuance. So
supply can fall below *M* over time, but issuance can never exceed *M − G* in total.

**The issuance cap declines on a fixed schedule** and can only be lowered:

```text
C_e = C_0 · d^(year of epoch e)        with 0 < d < 1
```

Once the headroom is used up, issuance stops permanently and fees alone pay nodes. Whether that
point is ever reached depends on how often fees fall short of the budget.

**Raising M or C is not a governance action.** Neither has a parameter that governance can
increase. Changing them would need a hard fork that every validator chooses to run, and this
project commits never to propose one. That commitment is the answer to the emergency mint
described on {doc}`built-to-last`.

## Fees

- **Fee unit.** Each operation has a gas cost in a published table; heavy work such as proof
  verification and encrypted computation costs more.
- **Split.** A share φ of every fee is burned; 1 − φ goes to that epoch's reward pool. Burning
  offsets issuance, but a larger φ means issuance must fill more of the budget early on, so φ is
  set together with *B* and *C* from Phase 1 data.
- **Under review: whether to burn a fixed share at all.** A
  [supply-policy simulation](https://sirrogersjackblood.github.io/SHARD-Network/economics.html) shows that while issuance tops up node
  rewards, a fixed burn lowers nothing: every SHRD burned is minted again, so its only effect is
  to use up headroom faster. It compares four rules (the flat burn, no burn with the surplus
  paid to stake, the Glacier rule, and a Snowpack hybrid without the dials) under quiet, steady,
  booming and boom-and-bust demand. The model is
  `site/economics-model.js`, tested with `node --test tools/economics/model.test.mjs`.
- **Preferred: the Glacier rule.** Chosen as the direction on 1 December 2026, with its numbers
  still open. One dial moves the reward budget toward a target share of SHRD locked in operator
  bonds and Blackfrost Reserve caches. The other burns fees above the budget only when supply has
  grown faster than its target. Surplus that is not burned builds the **Snowpack**, a savings
  pot capped at one year of the starting budget, which pays rewards in lean months before any
  new SHRD is minted. Named for how a glacier works: snow builds up in good seasons and melts in
  dry ones. A Snowpack hybrid without the dials was also compared: it mints the least through
  downturns, but it cannot steer how much SHRD is locked, so the Glacier rule was kept.
- **Draft Glacier numbers (simulated).** Locked-share target 50%, reached by a target that rises
  from the share locked at launch over two years; thermostat speed 0.02, moving the budget at
  most 2% a month; the budget kept between 75% and 200% of its starting level, so node operators
  are never squeezed; Snowpack capped at one year of the starting budget; surplus burned only
  while supply grows faster than 0% a year. With these, the simulation mints less new SHRD than
  paying all surplus to stake in every demand scenario (101.3M against 131.7M over ten years in
  the steady one). Chasing the full target from the first day instead mints more.
- **Pricing.** Whether the fee per gas unit is a simple minimum or adjusts with demand is open.

## Genesis allocation

No SHRD is sold at genesis. The genesis supply *G* is split into these buckets; their sizes are
open.

| Bucket | Purpose | Release |
|---|---|---|
| **Genesis operator bonds** | So the first node operators can post their self-bond without buying tokens | Locked: usable **only** as self-bond on an enrolled TPM identity; transferable only after a long holding period |
| **Ecosystem and grants** | Developers, audits, the bug bounty, research such as the ZK and FHE work | Released by governance in public, itemised grants |
| **Core contributors** | People who design, build and maintain SHARD | Long on-chain vesting with a cliff (for example one-year cliff, four-year linear) |
| **Treasury** | Operations, legal, infrastructure | Spent by governance with public reporting |
| **Contributor recognition** | May recognise testnet and hardware-survey participants | Only after legal review. **Nothing is promised to testers today** |

Node rewards do not need a bucket: they come from the issuance headroom *M − G*, which is not
created at genesis.

### Draft proposal: genesis bonds for the first 1,000 operators

:::{warning}
**Proposal pending legal review. Not an offer.** Nobody can claim this today, and it may change
or be dropped.
:::

To put real machines on the network at launch, the first cohort of operator bonds would go to
the first operators who prove their nodes are reliable, not to whoever signs up first:

| Rule | Draft |
|---|---|
| Who | The first **1,000** TPM identities to **qualify**, in order of qualifying |
| Qualify | Enrolled on the public testnet, Relay-level uptime for a set period (*W* days), never slashed |
| Amount | **10,000 SHRD each**, exactly one minimum self-bond: 10,000,000 SHRD for the cohort, 1% of the maximum supply |
| Lock | Bonded as that node's stake from genesis and locked for **90 days**; after that the normal unbonding delay applies |
| Forfeit | Returned to the operator-bond bucket if the node is slashed or leaves during the lock |
| Limit | One award per TPM identity. A TPM cannot prove who owns it, so one person running several qualifying machines could receive several awards; the qualification bar is the main protection |
| Later cohorts | The remaining 5,000 bonds in the bucket are released in later cohorts on the same rules, as the network grows |

**Why 1,000.** Enough independent machines to fill many key-holding committees and their
standbys from the first day, spread across vendors and owners, while staying at 1% of supply.

**Why 90 days.** Long enough to span several key-resharing periods and to show a node stays up,
so a bond cannot be taken and abandoned within a month. 30 days was considered and rejected as
too short.

Rewarding qualification instead of speed stops a single operator from claiming every slot in an
afternoon, and locking the tokens as stake means they do their job: securing the chain from
genesis.

## Draft numbers

:::{note}
These figures make the design concrete enough to model. They are a draft, set before any
measurement, and they change with Phase 1 data and legal review. They are not a forecast of
value.
:::

| Parameter | Draft value | Why |
|---|---|---|
| Maximum supply *M* | **1,000,000,000 SHRD** | With a 10,000 bond, up to 100,000 nodes could bond at the minimum, and 10,000 nodes would lock 10% of supply: room for a large, spread-out network |
| Minimum self-bond | **10,000 SHRD** | One bond per TPM identity is 0.001% of supply |
| Genesis supply *G* | 600,000,000 (60%) | The buckets below |
| Issuance headroom *M − G* | 400,000,000 (40%) | The only source of new SHRD, for node rewards |
| Issuance cap, year 1 | 60,000,000 (6% of *M*) | A ceiling, not a target: issuance only fills the gap between fees and the budget |
| Cap decline *d* | 0.85 per year | 60M × (1 + 0.85 + 0.85² + …) = 400M, so the cap can never exceed the headroom |
| Burned share of fees φ | 20% (under review) | The current draft. While issuance tops up rewards, a fixed burn offsets nothing and only uses headroom faster; see Fees |
| Operator bond lock | 90 days | See above |

```{image} diagrams/supply.svg
:alt: Ranked bars of the draft allocation of the 1 billion maximum supply: node rewards 40% (not created at genesis), ecosystem and grants 20%, core contributors 15%, treasury 15%, operator bonds 6%, contributor recognition 4%.
:class: diagram
```

| Bucket | Share of *M* | SHRD | Created at genesis |
|---|---|---|---|
| Node rewards (issuance headroom) | 40% | 400,000,000 | No: issued only to top up rewards |
| Ecosystem and grants | 20% | 200,000,000 | Yes |
| Core contributors | 15% | 150,000,000 | Yes, one-year cliff and four-year vesting |
| Treasury | 15% | 150,000,000 | Yes |
| Operator bonds | 6% | 60,000,000 | Yes, as 6,000 locked bonds; the first 1,000 at genesis |
| Contributor recognition | 4% | 40,000,000 | Yes, released only after legal review |
| **Total** | **100%** | **1,000,000,000** | 600,000,000 at genesis |

Community-facing uses (node rewards, ecosystem, operator bonds, recognition) make up 70% of the
maximum supply; contributors and treasury 30%. Nothing is sold.

Rules for every bucket:

- Vesting and locks are enforced on-chain, not by promises.
- The full allocation and the genesis file are published before launch and can be rebuilt by
  anyone.
- No bucket unlocks before mainnet has run for a set period.
- Allocations cannot change after genesis.

## Units

1 SHRD divides into 10¹⁸ base units (18 decimal places), the EVM standard, because the SHARD
chain is EVM-compatible ({doc}`open-decisions`).

## Legal

Before anything on this page becomes real, a legal review covers at least: whether SHRD would be
treated as a security anywhere it is offered or used, the contributor-recognition bucket, the
treasury and grant process, and sanctions rules that apply to privacy networks. This is a gate
in {doc}`roadmap` (Phase 2) and {doc}`rollout`.

## Decision status

<span class="status-decided">Decided</span> The ticker SHRD; a hard maximum supply that counts
every token created, so burns never free headroom; issuance only to top up node rewards, under a
declining cap that can only be lowered; a community-heavy genesis
with no sale, including locked genesis operator bonds.

<span class="status-open">Open</span> Confirming the Glacier rule's draft numbers above with
Phase 1 data, and whether it formally replaces the fixed burned share, pending legal review; a treasury share of fees; the draft numbers above (*M*, *G*, bucket sizes, the cap schedule) until Phase 1 data and
legal review confirm them; the reward budget *B*; the fee
pricing model; vesting terms; governance use; the qualification period *W*; and
whether the genesis operator bond proposal survives legal review.

<span class="status-trigger">Would change if</span> Phase 1 data show fees can never plausibly
cover node costs before the headroom runs out (the cap schedule or the burned share would be
revisited before launch, never after), or the legal review rules out part of this design.
