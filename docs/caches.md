# Blackfrost caches

A cache is SHRD locked inside Blackfrost Reserve for a fixed period: 3, 6, 8 or 14 months. While
it is locked, the cache backs the network and shares in its rewards, so it holds more SHRD when it
unlocks. Locking and unlocking both happen inside the private pool ({doc}`private-transfers`), so
nobody can tell whose cache it is.

:::{warning}
**Devnet only.** Cache rewards on the devnet are a stand-in for the Glacier rule's payouts
({doc}`token`) and are not real SHRD, there is no slashing yet, and the spend proofs are sound
but not yet zero-knowledge ({doc}`zk-layer`). Nothing here is an offer or a forecast.
:::

## How a cache works

1. **Lock.** You spend private notes and send one fixed amount (1, 10, 100 or 1,000 SHRD) into a
   new cache instead of to an address. The transaction carries the same zero-knowledge spend
   proof as any other, so the notes it spends cannot be traced.
2. **Grow.** Each epoch, the rewards for caches are shared between the lock periods by weight and
   by how much each holds, and raise that period's growth index. Your cache grows with its
   period's index until its unlock epoch, then its value is fixed.
3. **Claim.** After the unlock epoch, your wallet proves it knows the cache's secret key, inside
   the spend proof, and moves the cache's whole value into a new private note.

## Growth

Caches use share accounting, the same as the {doc}`supply simulator <token>` on the site's
Economics page.

| Lock period | Weight |
|---|---|
| 3 months | 1.00× |
| 6 months | 1.25× |
| 8 months | 1.40× |
| 14 months | 1.75× |

- Each period has a public **growth index** that starts at 1.
- A cache locked when its period's index is *I* holds `amount ÷ I` shares.
- Each epoch the cache reward *R* is split between periods in proportion to
  `weight × value locked`, and each period's index rises by its part divided by its shares.
- A cache is worth `shares × index`. Its value is frozen at its unlock epoch, so waiting to claim
  changes nothing.

On the real network the cache reward is the caches' part of what the Glacier rule pays to the
stake behind nodes, after operator commission ({doc}`node-incentives`).

## What is public and what is private

| | Public | Private |
|---|---|---|
| Lock | The amount, the lock period, the unlock epoch, one nullifier of the notes spent | Which notes were spent, who owned them |
| Cache record | Its tag, value and status | Its owner: the tag is `Poseidon2(ck)` for a one-time cache key |
| Claim | Which cache is claimed and its value | The new note and who owns it |

The cache key `ck` is derived from the owner's spending key and the lock's first nullifier, so a
wallet can always find its own caches again from its key alone, and two caches never share a key.
A cache tag uses its own domain tag (4), so it can never equal a note's owner tag.

A lock and its claim are linked to each other through the public record. Both ends sit inside the
pool, so the link shows that *some* holder locked and later claimed that amount, not who.

## Try it on a devnet

```text
shard-blackfrost lock 10 -months 3 -wallet alice.json
shard-blackfrost caches -wallet alice.json
shard-blackfrost claim -wallet alice.json
```

On the devnet a month of lock time is 10 epochs, and caches share 0.05 SHRD of stand-in rewards
each epoch. The pool's public figures, including each period's growth index, are at
`GET /v1/blackfrost/stats`, and every cache record at `GET /v1/blackfrost/caches`
({doc}`operator-api`).

## Risks and limits

- **Locked means locked.** A cache cannot be moved or claimed before its unlock epoch.
- **Rewards vary.** They depend on network rewards and on how much SHRD is locked. Past growth
  of an index says nothing certain about the future.
- **Slashing.** On the real network, stake behind a node that misbehaves can be cut, and caches
  backing it share that risk. The devnet has no slashing.
- **Amounts are public.** Cache amounts are fixed denominations to keep them alike, but each
  cache record is visible.

## Decision status

<span class="status-decided">Decided</span> Caches lock one fixed denomination into a public
record owned by a one-time tag; growth by share accounting with weighted lock periods; a claim
proves the cache key inside the spend proof and pays into a new private note; cache keys derived
from the spending key and the lock's first nullifier.

<span class="status-open">Open</span> The lock periods and weights; how cache rewards are taken
from the Glacier rule's payouts; how slashing reaches caches; whether cache amounts can be hidden
in later versions; and the legal review of the whole feature.

<span class="status-trigger">Would change if</span> legal review rules out part of the design, or
an anonymity analysis shows the public link between a lock and its claim reveals too much.
