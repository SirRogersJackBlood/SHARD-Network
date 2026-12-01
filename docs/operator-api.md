# Operator API (draft)

The read-only HTTP API that the node operator console uses. A testnet indexer will serve it;
until then the console runs on built-in demo data that follows this contract exactly. Writes
(bonding, delegating, commission, claiming) are EVM transactions signed in the operator's
wallet, not API calls.

All responses are JSON. Amounts are strings of base units (1 SHRD = 10¹⁸ base units) so no
precision is lost. Times are ISO 8601 UTC. Node IDs are the first 16 hex characters of
`SHAKE256(identity public key)` ({doc}`identity-keys`).

## Endpoints

| Method and path | Returns |
|---|---|
| `GET /v1/network` | Current epoch, epoch length, and the live incentive parameters |
| `GET /v1/operators/{address}/nodes` | Nodes whose stake is owned by this EVM address |
| `GET /v1/nodes/{id}` | One node: attestation, tier, uptime, Relay progress |
| `GET /v1/nodes/{id}/stake` | Self-bond, delegation, genesis bond lock, unbonding entries |
| `GET /v1/nodes/{id}/rewards?epochs=N` | Per-epoch availability and work rewards, newest last |
| `GET /v1/nodes/{id}/events?limit=N` | Quotes missed, tier changes, challenges failed, slashing |
| `GET /v1/blackfrost/stats` | Blackfrost Reserve pool figures: notes, spent markers, queue, recent settlements ({doc}`private-transfers`) |
| `GET /v1/blackfrost/feed?from=N`, `GET /v1/blackfrost/nullifiers?from=N` | The full public note feed and nullifier list, for wallets to scan locally |
| `GET /v1/blackfrost/caches?from=N` | Every cache record: tag, amount, lock period, unlock epoch, value, status ({doc}`caches`) |

## Shapes

```text
Network {
  chain_id: string, epoch: number, epoch_seconds: number,
  params: { min_self_bond: Amount, delegation_cap: Amount, relay_uptime_target: number,  // 0..1
            relay_window_epochs: number, genesis_bond_lock_days: number, commission_max: number }
}

Node {
  id: string, operator: Address, name?: string,
  status: "attested" | "missed-quote" | "jailed" | "unbonding",
  tier: "Node" | "Relay",
  attestation: { vendor: string, kind: "firmware" | "discrete", firmware: string,
                 ek_chain_verified: boolean, roca_weak: boolean, tpm_fail_warning: boolean,
                 image_match: boolean, last_quote_epoch: number, last_quote_at: Time },
  uptime_30d: number,                                    // 0..1
  relay: { uptime_in_window: number, epochs_in_window: number, qualified: boolean },
  committees_this_epoch: number
}

Stake {
  self_bond: Amount, delegated: Amount, delegators: number, commission: number,   // 0..1
  genesis_bond?: { amount: Amount, locked_until: Time },
  unbonding: [ { amount: Amount, completes_at: Time } ]
}

RewardEpoch { epoch: number, availability: Amount, work: Amount, commission_kept: Amount }

Event { epoch: number, at: Time, kind: "enrolled" | "missed-quote" | "tier-up" | "tier-down"
                                    | "challenge-failed" | "slashed" | "bonded" | "unbonded",
        detail: string, amount?: Amount }
```

## Decision status

<span class="status-decided">Decided</span> Read-only JSON over HTTPS for the console; amounts as
base-unit strings; all writes as wallet-signed EVM transactions; node IDs derived from the
identity key, never from the TPM.

<span class="status-open">Open</span> Who runs the indexer (any node, or a few public
endpoints); pagination and rate limits; whether events stream over WebSocket.

<span class="status-trigger">Would change if</span> the testnet's EVM module exposes the same data
directly enough that a separate indexer is unnecessary.
