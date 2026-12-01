# Architecture overview

Each layer runs on the one below it. The hardware layer only proves which machines may join.
Users stay private because of the privacy layer: no single laptop holds a usable key.

```{image} diagrams/layers.svg
:alt: Six stacked layers, from hardware attestation at the bottom to the application interface at the top.
:class: diagram
```

The diagram source is `docs/diagrams/layers.svg` in this repository. It is hand-written SVG
text, so edit it directly (see `docs/diagrams/README.md`).

## 1 · Hardware attestation

A machine may join only if its TPM 2.0 proves three things: it is a real chip from a known
hardware vendor, it is not already registered, and it booted the signed SHARD image. This layer
admits and removes machines. It holds no user data and its guarantees are allowed to fail for
one machine at a time without exposing users. See {doc}`node-hardware`.

## 2 · Node OS image

Nodes boot a dedicated, signed image with a read-only root. The node's signing seed and its
threshold-key share are sealed to the image's PCR values, so a modified OS cannot unseal them.
This raises the cost of running altered code; it does not stop an owner from reading memory.
See {doc}`node-os-attestation`.

## 3 · Transport

All node-to-node and client-to-node traffic is encrypted with the X25519MLKEM768 hybrid
group in TLS 1.3 (RFC 10024), so recorded traffic stays safe against a future quantum attacker. Protocol
messages are signed with the node's SLH-DSA identity. Peer selection is spread across
independent operators to resist eclipse attacks.

## 4 · Committees and coordination

A public randomness beacon picks committees from attested, staked nodes each epoch. Committees
are sized for laptop churn, with a standby committee ready to take over. SHARD is its own L1
chain ({doc}`open-decisions`): a BFT consensus (CometBFT-style) orders transactions, and only
TPM-attested, staked nodes may validate.

## 5 · Privacy layer

This is the layer that keeps users private. Long-lived keys exist only as t-of-n shares created
by distributed key generation and refreshed by proactive resharing. Owned state is protected by
zero-knowledge proofs; shared state is computed on under threshold FHE. See
{doc}`privacy-layer`.

**Data availability** runs beside it. Encrypted state and proofs are stored with RedTail-X 4+2
erasure coding so data survives offline laptops ({doc}`data-availability`). Erasure coding provides availability only; it
is **not** a secrecy mechanism, because parity shares leak data.

## 6 · Application interface

Applications run on the SHARD chain itself: users submit encrypted transactions and receive
results with a proof or threshold signature. Other chains reach SHARD through one rate-limited
light-client bridge. The chain is EVM-compatible; privacy features are built-in modules that
contracts call ({doc}`open-decisions`). The first app is the operator console
({doc}`operator-api`).

## Decision status

<span class="status-decided">Decided</span> The layer order; the rule that layers 1–2 may gate
membership but may never be the reason data stays secret; SHARD as its own L1 with BFT
consensus; an EVM-compatible execution layer.

<span class="status-open">Open</span> Validator set size, epoch length, and how the privacy
modules are exposed to EVM contracts.

<span class="status-trigger">Would change if</span> Phase 1 benchmarks show threshold FHE is
too slow on laptops; layer 5 would then ship ZK-only for v1.
