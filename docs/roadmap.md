# Roadmap

Phases are in order, not to scale, and **no dates are set**. Each phase ends at a review gate;
the next phase starts only when its gate passes. Some planning work has been pulled forward, but
no gate is skipped: a later item being drafted does not open a later phase.

```{image} diagrams/roadmap.svg
:alt: Five phases in order with a review gate between each.
:class: diagram
```

**Where SHARD is now:** Phase 0 is complete; **Phase 1 is in progress**, with the public hardware
survey as the current focus.

## Phases and gates

### Phase 0 · Documentation site · *complete*

The specification on this site.

**Gate G0 (passed):** every page exists; the acceptance checklist passes (`build.ps1 -Check`);
the deployment-shape and execution rows of {doc}`open-decisions` have answers: an own L1 chain
with EVM execution.

### Phase 1 · Prototypes and benchmarks · *in progress*

| Item | Status |
|---|---|
| **Public hardware survey:** volunteers run the {doc}`hardware test <test-your-hardware>`; see {doc}`rollout` for the release process | Test ready; recruiting volunteers now |
| TPM enrollment and per-epoch quotes on real laptops from each vendor root, including Pluton machines | Working on one Intel PTT laptop (`node/`, {doc}`node-hardware`), hardened after a code review; other vendors still to test |
| Proof system benchmark and the first circuit | **Done:** Stwo chosen ({doc}`zk-layer`); spend circuit built, about 0.6 s per proof on a 2017 laptop, with a candidate hiding mode awaiting review |
| DKG and proactive resharing across a committee of laptops with realistic churn | Not started: the core of the design and the largest open piece |
| Benchmarks: SLH-DSA and ML-DSA signing, and threshold FHE on consumer CPUs | SLH-DSA in use in `node/`; threshold FHE not started |
| Reference node image: reproducible UKI build, dm-verity root, signed PCR policy, sealing across an update | Not started |
| Measured node uptime, to size *t* and *n* | Waits on survey volunteers running nodes |

**Gate G1:** the proof system and FHE scheme are chosen (or ZK-only v1 is chosen); committee
sizes are set from measurements; an external reviewer has read the cryptography register.
*Proof system chosen; the rest open.*

### Phase 2 · Token and contract planning · *partly drafted early*

| Item | Status |
|---|---|
| Token role and supply model, with the operator treasury sized before launch | Drafted ({doc}`token`); supply rules simulated, with the Glacier rule and its Snowpack preferred and tuned |
| Contract model and execution environment | EVM chosen; the chain runs as a local testnet ({doc}`chain`, {doc}`developers`) |
| Bridge design, if any, with rate limits | Not started |
| Legal review of the token and of operating a privacy network | Not started |

**Gate G2:** funding model documented; legal review complete; governance model chosen.

### Phase 3 · Public testnet · *not started*

- Permissionless testnet with no value at stake.
- In the chain: validators admitted only with a verified TPM enrollment; Blackfrost Reserve as a
  chain module, so deposits and withdrawals are real transfers; Glacier rule rewards.
- Public infrastructure: seed nodes, a faucet, a block explorer, the browser wallet, and the EVM
  chain ID registered.
- External audits of the node, the privacy layer and any bridge.
- Bug bounty open from the first day of the testnet.

**Gate G3:** audit findings resolved or documented in {doc}`known-limits`; the name has passed
its trademark and collision check.

### Phase 4 · Launch decision

A launch happens only if every earlier gate passed. This site makes no launch-date commitment.

## Done ahead of its phase

Drafted early so the design can be tested, each still subject to its phase's gate:

- **Token and supply design**, with an interactive [supply simulator](https://sirrogersjackblood.github.io/SHARD-Network/economics.html).
- **Blackfrost Reserve** private transfers and **caches** on the devnet ({doc}`private-transfers`,
  {doc}`caches`).
- **The SHARD chain** as a local four-validator testnet, with example contracts
  ({doc}`chain`, {doc}`developers`).
- **RedTail-X** data availability ({doc}`data-availability`).

## Next steps

In order:

1. **Hardware survey.** Laptops from every TPM vendor through the test, which also starts the
   uptime data that sizes committees.
2. **Threshold keys.** A key-generation and resharing prototype across laptops: the missing
   core of the design.
3. **Attested validators** in the chain, so only TPM-enrolled machines can validate.
4. **Blackfrost as a chain module**, replacing the devnet's unbacked deposits and withdrawals.
5. **External reviews**, started early because they take longest: a cryptographer for the
   spend circuit and its hiding argument, and a lawyer for the token and privacy features.

## Decision status

<span class="status-decided">Decided</span> Five phases with a review gate between each; no
dates; later work may be drafted early but never opens a later phase before its gate.

<span class="status-open">Open</span> The order of steps 2 to 5 above, and who performs the
external reviews.

<span class="status-trigger">Would change if</span> the hardware survey shows too few laptops can
run a node, which would reopen the design before Phase 2 continues.
