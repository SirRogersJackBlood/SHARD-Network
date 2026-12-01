# Jam: private transfers

Jam lets people hold and send SHRD without publishing who paid whom or how much. It applies
the idea behind Bitcoin coinjoins (many people's coins moving together so they cannot be told
apart) but uses zero-knowledge proofs, so each payment hides among **every** note in the pool,
not just the people in one round.

:::{warning}
**Devnet stand-in.** A real spend carries a Stwo zero-knowledge proof ({doc}`zk-layer`). That
circuit is not written yet, so on the devnet a spend **reveals its details to the verifier**:
devnet transfers are hidden from other users, not from the devnet verifier. Everything else on
this page runs as described.
:::

## How it works

| Step | What is public | What stays private |
|---|---|---|
| **Deposit** a fixed amount: 1, 10, 100 or 1,000 SHRD | The amount and the depositor's public address | The new note's owner and its future spends |
| **Transfer** inside the pool, any amount | A proof, the spent-note markers (nullifiers), new note commitments and encrypted notes | Sender, recipient, amount and which notes were spent |
| **Withdraw** a fixed amount to a public address | The amount and the recipient address | Which notes paid for it |

Deposits, transfers and withdrawals are **settled together at the end of each epoch, in a
shuffled order**. If fewer than 4 transactions are waiting, the batch is held for up to 3
epochs, so a lone transaction is not settled on its own.

### Notes, commitments and nullifiers

- A **note** is a value, an owner tag and two random values. Only its **commitment**, a hash of
  all four, goes on chain.
- The **owner tag** is a hash of the owner's **nullifier key**. Spending proves knowledge of that
  key without showing it.
- A note's **nullifier** is a hash of the nullifier key and the commitment. Publishing it marks
  the note spent; nobody without the key can link it to the commitment.
- Commitments live in an append-only Merkle tree of depth 32. A spend proves its note is in a
  recent version of the tree (the **anchor**).

Commitments and nullifiers currently use SHAKE256 as a stand-in. The hash used inside the spend
proof is still an open decision (a standard hash, or Poseidon2 after external review).

### Encrypted notes and viewing keys

Each new note is encrypted to its recipient with a **hybrid post-quantum scheme**:
ML-KEM-768 ([FIPS 203](https://csrc.nist.gov/pubs/fips/203/final)) and X25519
([RFC 7748](https://www.rfc-editor.org/rfc/rfc7748)) are combined with SHAKE256 into one key,
which encrypts the note with AES-256-GCM. The note commitment is bound as associated data, so a
ciphertext cannot be attached to another note. Recorded today, a note stays unreadable to a
future quantum computer as long as ML-KEM holds.

Wallets find their notes by trying to decrypt every published note. A **viewing key** can do the
same: an owner can hand it to an accountant, auditor or tax office, who then sees the notes sent
to that address but **cannot spend them**. It contains no nullifier key.

### Wallets learn nothing from the service, and tell it nothing

A wallet downloads **the whole** note feed and **the whole** nullifier list, rebuilds the tree
locally and works out its own balance and paths. It never asks "is my note spent?" or "what is
my note's path?", questions that would reveal which notes it owns.

## Infrastructure

| Component | Role | Devnet today |
|---|---|---|
| Pool state | The note tree, nullifier set, epoch queue and settlement | `node/jam` inside `shard-verifier`; on the real network, a chain module checked by every validator |
| Relays | Accept transactions and hold them until the epoch batch, so timing does not reveal the sender; paid relay work in {doc}`node-incentives` | Submissions go straight to the devnet verifier |
| Data availability | Each epoch's new notes are encoded with RedTail-X so they survive offline nodes ({doc}`data-availability`) | Bundle encoded and its manifest ID recorded per epoch |
| Public feed | Note feed, nullifier list and pool figures | `GET /v1/jam/feed`, `/v1/jam/nullifiers`, `/v1/jam/stats` |
| Wallets | Keys, scanning, local tree, building transactions | `shard-jam` command-line wallet; the browser wallet comes with the testnet |
| App | Pool figures, how-to and wallet | The **Jam** tab of the platform app |

Try it on a devnet:

```text
shard-verifier -epoch 5
shard-jam new -wallet alice.json
shard-jam new -wallet bob.json
shard-jam address -wallet bob.json -out bob.json.addr
shard-jam deposit 100 -wallet alice.json
shard-jam send 42.5 -to bob.json.addr -wallet alice.json
shard-jam balance -wallet bob.json
shard-jam withdraw 10 -to 0xPublicAddress -wallet bob.json
```

## Privacy limits

- **The anonymity set is the pool.** A spend hides among all notes ever created. A young or small
  pool hides less, and the app shows the pool's size openly.
- **Entry and exit are visible.** Deposits and withdrawals show their amount and public address.
  Fixed amounts and shared batches make them hard to match up, not impossible: depositing 100
  and withdrawing 100 an epoch later is easy to link.
- **Timing and network data.** Proofs hide content, not who connected when. Relay batching
  reduces this, and wallets should connect through relays rather than directly.
- **Viewing keys are powerful.** Anyone holding one sees everything sent to that address.

## Legal stance

Jam is a privacy feature of a payments network, not a mixing service. There is no operator who
holds funds or matches users, users can disclose their own history with viewing keys, and the
project will not market Jam as a way to hide the origin of funds. This matters: in 2025 the
founder of Tornado Cash was convicted in the United States of conspiring to operate an
unlicensed money transmitting business ([U.S. Department of Justice](https://www.justice.gov/usao-sdny/pr/founder-tornado-cash-crypto-mixing-service-convicted-knowingly-transmitting-criminal)).
Jam goes through the legal review in {doc}`roadmap` before any network with real value
includes it.

The name "Jam" is also used by a Bitcoin JoinMarket wallet ([joinmarket-webui/jam](https://github.com/joinmarket-webui/jam)).
It is a working name here and is part of the name check before any public launch.

## Decision status

<span class="status-decided">Decided</span> A shielded pool of encrypted notes with commitments,
nullifiers and a depth-32 note tree; fixed-amount deposits and withdrawals; shuffled settlement
at epoch end with a minimum batch; hybrid ML-KEM-768 + X25519 note encryption with AES-256-GCM;
viewing keys; wallets that download everything and query nothing specific.

<span class="status-open">Open</span> The Stwo spend circuit and its in-circuit hash; the batch
size and hold time; whether amounts above 1,000 SHRD get their own denomination; the relay
submission protocol; an outgoing viewing key (to show spends as well as receipts); the final
name; the legal review.

<span class="status-trigger">Would change if</span> legal review rules out part of the design, or
measurements show the pool too small for fixed amounts to give real cover at launch (deposits and
withdrawals would then wait for a larger pool).
