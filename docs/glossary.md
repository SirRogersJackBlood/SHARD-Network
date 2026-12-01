# Glossary

AK (Attestation Key)
: A restricted signing key created inside the TPM that can only sign TPM-generated data such as
  quotes. It cannot be exported.

Blackfrost Reserve
: SHARD's private transfers: a shielded pool where payments hide among every note ever created
  ({doc}`private-transfers`). It was called "Jam" during development.

Cache (Blackfrost)
: SHRD locked in Blackfrost Reserve for 3, 6, 8 or 14 months. It backs the network, grows with
  its lock period's index, and is claimed into a new private note when it unlocks
  ({doc}`caches`).

Burn
: Permanently destroying tokens. A fixed share of every SHARD fee is burned, and burned SHRD
  never frees room for new issuance.

CKKS
: An FHE scheme for approximate arithmetic on vectors of real or complex numbers.

Committee
: The set of nodes chosen for one epoch to hold shares of a threshold key and perform its
  operations.

dm-verity
: A Linux feature that checks every block of a read-only filesystem against a signed hash tree,
  so modified files are detected on read.

DKG (Distributed Key Generation)
: A protocol in which a committee jointly creates a key so that each member ends up with one
  share and the full key never exists anywhere.

ECDAA (Elliptic-Curve Direct Anonymous Attestation)
: A TPM 2.0 feature that proves a key belongs to some genuine TPM from an approved group without
  revealing which TPM.

Delegation
: Holders assigning stake to a node operator they trust. In SHARD it is capped per node and
  shares in both rewards and slashing.

Erasure coding
: Adding redundant shards so data can be rebuilt after some shards are lost. RedTail-X turns 4
  data shards into 6, and any 4 rebuild the data.

EK (Endorsement Key)
: A key unique to each TPM, with a certificate from the chip vendor. It identifies the chip and
  roots its hardware identity.

Epoch
: A fixed period after which nodes re-attest, committees rotate and key shares are refreshed.

FHE (Fully Homomorphic Encryption)
: Encryption that allows arbitrary computation on ciphertexts, producing an encrypted result.

fTPM / dTPM
: A firmware TPM runs inside the main processor's security subsystem (Intel PTT, AMD fTPM). A
  discrete TPM is a separate chip on the motherboard bus.

Glacier rule
: The preferred supply rule for SHRD ({doc}`token`). One dial moves the reward budget toward a
  target share of SHRD locked; the other burns surplus fees only when supply grows faster than
  its target. Unburned surplus builds the Snowpack.

IMA (Integrity Measurement Architecture)
: A Linux subsystem that measures files before they are executed or read and can enforce an
  allowlist.

Issuance cap
: The most new tokens that may be created in an epoch. SHARD issues only enough to fill the
  gap between fees and the reward budget, never more than the cap, and the cap can only be
  lowered.

KMAC
: A keyed hash and key-derivation function built on Keccak, specified in NIST SP 800-185.

ML-DSA / ML-KEM / SLH-DSA
: NIST post-quantum standards for lattice signatures (FIPS 204), lattice key encapsulation
  (FIPS 203) and stateless hash-based signatures (FIPS 205).

Note (Blackfrost Reserve)
: A private coin in the shielded pool: a value, an owner tag and randomness. Only its
  commitment is public.

Nullifier
: A value published when a note is spent. Only the note's owner can compute it, and it cannot
  be linked to the note it spends.

PCR (Platform Configuration Register)
: A TPM register that can only be extended (new = hash(old ‖ measurement)), so its value records
  the sequence of everything measured during boot.

Pluton
: A security processor built into some newer laptop CPUs that can provide the TPM 2.0 function.

Post-quantum
: Classical algorithms, run on ordinary computers, that are believed to resist attacks by
  quantum computers. It does not imply any quantum hardware.

Proactive resharing
: Re-randomising the shares of a threshold key, possibly to a new committee, without changing
  the key, so that old shares become useless.

Quote
: A TPM statement, signed by an AK, of selected PCR values plus caller-supplied data such as a
  nonce.

RedTail-X
: SHARD's 4+2 erasure code for data availability, with Merkle commitments so corrupt shards are
  detected and storage can be challenged ({doc}`data-availability`). It does not hide data.

Relay
: A node tier earned by proving high uptime over a rolling window. Relays carry more traffic
  and data, stand by for committees, and earn at a higher availability weight.

Sealing
: Encrypting data to a TPM so that it can only be decrypted when the PCRs satisfy a policy.

Self-bond
: The minimum stake every TPM identity must lock itself before it can join. It is the price of
  an identity and the first thing slashed for misbehaviour.

Shielded pool
: The shared set of encrypted notes behind Blackfrost Reserve. A spend hides among every note in it.

Shamir secret sharing
: Splitting a secret into *n* shares as points on a random polynomial of degree *t − 1*; any *t*
  shares recover it and fewer reveal nothing.

SHRD
: The planned native token of the SHARD chain, used for fees, stake and node rewards. None
  exists yet.

Slashing
: Confiscating some or all of a node's stake as a penalty for provable misbehaviour.

Snowpack
: The Glacier rule's savings pot: surplus fees saved in busy months, capped at one year of the
  starting reward budget, and spent on rewards in lean months before any new SHRD is minted.
  The Snowpack hybrid, also simulated, uses it without the Glacier rule's dials.

STARK
: A family of transparent zero-knowledge proof systems that rely only on hash functions, and are
  therefore the post-quantum candidate for SHARD.

Sybil attack
: One party running many identities to gain disproportionate influence.

t-of-n
: A threshold scheme where any *t* of *n* share holders can act and *t − 1* cannot.

TFHE
: An FHE scheme with fast bootstrapping, suited to boolean and small-integer computation.

TPM (Trusted Platform Module)
: A standard hardware security component (TCG TPM 2.0) that stores keys, records boot
  measurements and produces signed attestations.

UKI (Unified Kernel Image)
: A single signed EFI binary containing the kernel, initrd and command line, so the whole boot
  payload is measured and verified as one unit.

Viewing key
: A read-only key that finds and decrypts the notes sent to an address, without being able to
  spend them. Owners can give it to an auditor.

vTPM
: A virtual TPM provided by a hypervisor or cloud. SHARD rejects it because its EK does not chain
  to a hardware vendor.

ZK (Zero-knowledge proof)
: A proof that a statement is true which reveals nothing beyond that fact.
