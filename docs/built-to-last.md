# Built not to go under

No project can promise it will last, and SHARD does not. What it can do is look at exactly what
ended or nearly ended the networks before it, and design against each one from the start.

## Five ways networks die, and SHARD's answer to each

### 1. One hardware break exposes everyone

**What happened:** physical attacks on server enclaves ([wiretap.fail](https://wiretap.fail),
[tee.fail](https://tee.fail)) threatened the single shared seed that protected every Secret
Network user ([roadmap](https://scrt.network/blog/secret-network-2026-roadmap)).

**SHARD's answer:** there is no single secret. Breaking into one computer, even with full
physical access, gets the attacker one share of a key, which is useless alone. Shares are refreshed
regularly, so an attacker would have to break many independent machines within one short
window.

### 2. Closing the doors to stay safe

**What happened:** to contain those attacks, Secret Network restricted who could run a validator ([roadmap](https://scrt.network/blog/secret-network-2026-roadmap)).

**SHARD's answer:** security does not depend on who runs a node, so membership can stay open.
The security chip only proves "one real computer, untampered software"; stake and
cryptography do the rest.

### 3. A bridge gets drained

**What happened:** about $4.7M was taken through a bridge route into Secret Network ([crypto.news](https://crypto.news/axelar-shuts-down-secret-network-bridge-routes-after-4-7m-exploit/)).

**SHARD's answer:** as few bridges as possible, each audited and rate-limited, so a single
bug cannot drain everything at once. SHARD plans a single light-client bridge, which checks the
other chain's consensus itself instead of trusting a small group of signers.

### 4. The team that runs it leaves

**What happened:** SCRT Labs ended support for Secret Network on 1 September 2026 ([CryptoSlate](https://cryptoslate.com/layer-1-network-dilutes-supply-by-75-overnight-to-fund-survival-after-main-developer-quits/)).
Zero was switched off by the company that ran it ([The Block](https://www.theblock.co/post/402296/zero-network-wind-down)).

**SHARD's answer:**

- Everything is open source from day one, with builds anyone can reproduce byte for byte.
- The design is written down in full (this site), so a new team can pick it up.
- More than one maintainer, and external reviewers, before anything goes live.
- Node software runs on ordinary computers, so the network does not depend on any one
  company's data centre.

### 5. The money runs out

**What happened:** Zero ended because running its own chain was not worth it for the team
([The Block](https://www.theblock.co/post/402296/zero-network-wind-down)). Secret Network
minted about 75% more SCRT in one go to keep operating ([RootData](https://www.rootdata.com/news/733391)).

**SHARD's answer:**

- **A chain that is cheap to run.** SHARD does run its own chain, the expensive choice that ended
  Zero. It keeps the cost down by having laptops and desktops validate instead of data-centre
  servers, by reusing reviewed consensus code instead of writing its own, and by using standard
  open-source tooling for explorers and wallets.
- **Costs are known before launch.** Operators run laptops, not servers. The treasury that pays
  them is sized before launch, and the funding model is decided before any token exists.
- **No emergency mints.** Any token supply rule is set before launch and does not change in a
  crisis.

## What could still sink SHARD

Being honest about this is part of the plan:

| Risk | What would happen | What we do about it |
|---|---|---|
| Computing on encrypted data is too slow on laptops | Shared private apps are not practical | Measure it early; if needed, version 1 offers proofs only |
| Not enough people run nodes | Key groups get too small to be safe | Measure laptop uptime first; size groups from real data |
| Nobody needs it | No usage, no fees | Pick one real first user before building the token |
| The project's own new cryptography has a flaw | Users exposed | Only reviewed standards protect user data; see {doc}`crypto-register` |
| Rules for privacy networks tighten | Legal exposure, delistings | Legal review before any token work |

The {doc}`known-limits` page lists the technical attacks that remain possible.
