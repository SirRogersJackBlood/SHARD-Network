# Roadmap

Phases are in order, not to scale, and **no dates are set**. Each phase ends at a review gate;
the next phase starts only when its gate passes. Token and contract planning starts in Phase 2,
after the prototypes show what laptops can actually run.

```{image} diagrams/roadmap.svg
:alt: Five phases in order with a review gate between each.
:class: diagram
```

## Phases and gates

### Phase 0 · Documentation site

The specification on this site.

**Gate G0:** every page exists; the acceptance checklist passes (`build.ps1 -Check`); the
deployment-shape and execution rows of {doc}`open-decisions` have answers.

### Phase 1 · Prototypes and benchmarks

- **Public hardware survey:** volunteers run the {doc}`hardware test <test-your-hardware>`;
  see {doc}`rollout` for the release process and gates.
- TPM enrolment and per-epoch quotes on a sample of real laptops from each vendor root,
  including Pluton machines. *Started:* `prototype/tpm-enroll/`, first run on an Intel PTT
  laptop (see {doc}`node-hardware`).
- Reference node image: reproducible UKI build, dm-verity root, signed PCR policy, sealing and
  resealing across an update.
- DKG and proactive resharing across a committee of laptops with realistic churn.
- Benchmarks: SLH-DSA and ML-DSA signing, the candidate STARK prover, and threshold FHE on
  consumer CPUs.
- Measured node uptime, to size *t* and *n*.

**Gate G1:** the proof system and FHE scheme are chosen (or ZK-only v1 is chosen); committee
sizes are set from measurements; an external reviewer has read the cryptography register.

### Phase 2 · Token and contract planning

- Token role and supply model, with the operator treasury sized before launch.
- Contract model and execution environment, following the Phase 0 answers.
- Bridge design, if any, with rate limits.
- Legal review of the token and of operating a privacy network.

**Gate G2:** funding model documented; legal review complete; governance model chosen.

### Phase 3 · Public testnet

- Permissionless testnet with no value at stake.
- External audits of the node, the privacy layer and any bridge.
- Bug bounty open from the first day of the testnet.

**Gate G3:** audit findings resolved or documented in {doc}`known-limits`; the name has passed
its trademark and collision check.

### Phase 4 · Launch decision

A launch happens only if every earlier gate passed. This site makes no launch-date commitment.
