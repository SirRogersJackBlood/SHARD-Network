# SHARD Network

:::{important}
**Status: design draft, not live.** This site specifies a network that does not exist yet.
There is no mainnet, no public testnet, no token and no software release. A local testnet of
the SHARD chain runs on one computer for developers ({doc}`developers`). Nothing here is an
offer or a forecast.
:::

## What SHARD is

**SHARD** (short form **SHRD**) is a private-compute network in the spirit of [Secret Network](https://scrt.network),
redesigned so that **no single machine ever holds a secret worth stealing**.

- **Nodes run on ordinary laptops and desktops.** There is no server-CPU or enclave requirement.
- **TPM 2.0 is the gatekeeper.** It proves each node is real hardware, one identity per machine,
  booted into an untampered image. It never guards user plaintext.
- **Cryptography provides privacy.** Zero-knowledge proofs, threshold keys and threshold FHE keep
  users private even though every operator can read their own machine's memory.
- **Post-quantum by default.** Long-term identities and signatures use NIST post-quantum standards.

## The name

*SHARD* is a plain English word: a fragment of something larger. That is the core design rule.
Every long-lived secret is split into shards held by different machines, and no single shard
is useful on its own.

Read as an acronym, SHARD stands for **S**ecret-sharing, **H**ardware-**A**ttested,
**R**esilient, **D**istributed network. **SHRD** is the short form used in identifiers and
domain-separation labels (for example the key-derivation label `SHRD-key`, see
{doc}`identity-keys`). It is also the name of the network's planned native token
({doc}`token`). No SHRD exists yet.

Earlier internal drafts used a different working name. The name still needs a trademark and
collision check before any public launch (see {doc}`open-decisions`).

## How to read this site

Every specification page has three parts:

- <span class="status-decided">Decided</span> what the design commits to now.
- <span class="status-open">Open</span> what is still being chosen.
- <span class="status-trigger">Would change if</span> the evidence that would reopen a decision.

New here? Read {doc}`plain-english`, see {doc}`how SHARD compares <compare>`, and why it is {doc}`built not to go under <built-to-last>`. You can help today by
running the {doc}`hardware test <test-your-hardware>` on your computer.

For the technical design, start with {doc}`why` and {doc}`threat-model`, then {doc}`architecture`.
Developers: start at the {doc}`developer dashboard <developers>`.

```{toctree}
:caption: Start here
:maxdepth: 1

plain-english
compare
built-to-last
test-your-hardware
```

```{toctree}
:caption: Build on SHARD
:maxdepth: 1

developers
chain
```

```{toctree}
:caption: Background
:maxdepth: 1

why
threat-model
architecture
```

```{toctree}
:caption: Specification
:maxdepth: 1

node-hardware
node-os-attestation
node-software
identity-keys
node-incentives
token
operator-api
privacy-layer
zk-layer
private-transfers
caches
data-availability
crypto-register
known-limits
```

```{toctree}
:caption: Planning
:maxdepth: 1

open-decisions
roadmap
rollout
```

```{toctree}
:caption: Reference
:maxdepth: 1

glossary
contributing
```
