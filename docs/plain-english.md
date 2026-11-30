# SHARD in plain English

:::{note}
SHARD is a design in progress. There is no network, token or reward yet. Today you can
{doc}`test whether your computer could take part <test-your-hardware>`.
:::

## The problem

Blockchains are public. Every balance, trade and vote is visible to anyone, forever. That rules
out a lot of useful things: private auctions, payroll, medical data, sealed-bid voting, trading
without being front-run.

Privacy networks try to fix this by letting computers work on data **without anyone seeing
it**. The hard part is: whose computer, and why should you trust it?

## How earlier networks answered

The best-known privacy network put one master secret inside a special locked area of every
server's processor (an "enclave") and trusted the chip to keep it hidden. When researchers
found ways to open those locked areas with physical access, the single secret that protected
everyone was at risk, and the network had to restrict who could run a server. See
{doc}`compare` for the details and sources.

## How SHARD answers

**No computer ever holds a secret worth stealing.**

- **Keys are cut into pieces.** Every important key is split into shares spread across many
  independent computers. A share on its own is useless. Using the key takes a large group of
  them working together, and the pieces are reshuffled regularly so stolen pieces go stale.
- **Your data stays sealed while it is used.** SHARD uses well-studied mathematics
  (zero-knowledge proofs and encryption you can compute on) so computers can check and process
  data they cannot read.
- **The chip is an ID badge, not a safe.** Every modern laptop has a small security chip (a
  TPM). SHARD uses it only to prove "this is one real computer, running untampered software".
  It never relies on the chip to hide anything.
- **Ordinary computers can join.** Laptops and desktops, not data-centre servers. More
  independent operators makes the pieces harder to collect.
- **Ready for quantum computers.** SHARD uses the new NIST standards designed to resist future
  quantum computers, so data recorded today stays private later.

## What SHARD is for

SHARD is its **own blockchain built for privacy**. Apps run on it, users send it encrypted
transactions, and anyone can check the results were computed correctly without seeing the data.
Other blockchains can reach it through a single, carefully limited bridge.

Running a whole blockchain costs money every day, which is what ended other projects. SHARD
keeps that cost down by having ordinary laptops and desktops run it instead of data-centre
servers; see {doc}`built-to-last`.

## What happens next

1. **Hardware test (now).** Volunteers run a small, open-source test on their computer and
   share the result. This tells us which laptops can join. {doc}`Run the test <test-your-hardware>`.
2. **Prototypes.** Build and measure the key-splitting, the proofs and the node software on
   real laptops.
3. **Public testnet.** Anyone can run a node, with nothing of value at stake, while outside
   experts try to break it.
4. **Launch decision.** Only if every earlier step passed its review.

The full plan, and an honest list of what is not built yet, is on {doc}`rollout`.

## Common questions

**Is there a token I can buy?**
No. A native token called SHRD is being designed ({doc}`token`), but none exists and none is
for sale. Nothing on this site is an offer.

**Can I earn anything by testing?**
Not today. The hardware test is volunteer work that helps decide whether the design is
practical.

**Does the test touch my files or install anything permanent?**
No. It creates one temporary key inside your security chip, deletes it when it finishes, and
writes a small report file you choose whether to share. See {doc}`test-your-hardware`.

**Who runs SHARD?**
It is open source from day one. The goal is that no single company or team is needed to keep it
running; see {doc}`built-to-last`.
