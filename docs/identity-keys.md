# Identity and keys

## Key inventory

| Key | Algorithm | Where it lives | Lifetime |
|---|---|---|---|
| Endorsement Key (EK) | TPM vendor key (RSA or ECC) | Inside the TPM, never exported | Life of the chip |
| Attestation Key (AK) | RSA-2048 (default) or ECC P-256, restricted signing; ECC refused on firmware with known ECDSA flaws | Inside the TPM, never exported | Re-created on re-enrolment |
| Node identity key | SLH-DSA-SHAKE-128s ([FIPS 205](https://csrc.nist.gov/pubs/fips/205/final)) | Derived from a seed sealed to the PCR policy | Life of the enrolment |
| Transport keys | ML-KEM-768 ([FIPS 203](https://csrc.nist.gov/pubs/fips/203/final)) + X25519 ([RFC 7748](https://www.rfc-editor.org/rfc/rfc7748)) | Ephemeral, per session | One session |
| Threshold key shares | Scheme-dependent (see {doc}`privacy-layer`) | Sealed to the PCR policy | Refreshed every resharing epoch |
| User keys | SLH-DSA or ML-DSA ([FIPS 204](https://csrc.nist.gov/pubs/fips/204/final)) | User wallet | User-controlled |

## SLH-DSA node identity

The node identity uses the **SLH-DSA-SHAKE-128s** parameter set, reused from the E46 profile.
It is a stateless hash-based signature, so its security rests only on SHAKE256 and it carries no
risk of state reuse.

| Parameter set | Public key | Signature | Note |
|---|---|---|---|
| SLH-DSA-SHAKE-128s | 32 B | 7,856 B | Default for node identity; small keys, slow signing |
| ML-DSA-44 | 1,312 B | 2,420 B | To evaluate where signature size or signing speed matters (per-message gossip) |

## Key derivation (KMAC256)

All node and user sub-keys derive from a 256-bit seed with KMAC256
([SP 800-185](https://csrc.nist.gov/pubs/sp/800/185/final)). The rule is the E46 rule under a new
domain label:

```text
okm = KMAC256(K = seed,
              X = u32be(len(account)) ‖ account ‖ u64be(index),
              L = 384 bits,
              S = "SHRD-key v1")

SK.seed ‖ SK.prf ‖ PK.seed = okm          # 3 × 16 bytes for SLH-DSA-SHAKE-128s
(pk, sk) = slh_keygen_internal(SK.seed, SK.prf, PK.seed)   # FIPS 205
```

- The account field is length-prefixed and the index is fixed-width so that two different
  (account, index) pairs can never produce the same input.
- The customization string `S` separates SHARD keys from E46 keys made from the same seed.
- The version suffix (`v1`) allows a future derivation change without colliding with old keys.

## Binding the identity to a TPM quote

During enrolment ({doc}`node-hardware`, step 4) the node asks its TPM for a quote whose
`qualifyingData` is

```text
qualifyingData = SHAKE256("SHRD-bind v1" ‖ verifier_nonce ‖ identity_pk, 32 bytes)
```

The verifier checks that the quote is signed by the AK proven in step 2, that the PCRs match a
published image, and that the hash matches the identity key being registered. From then on, the
network trusts the SLH-DSA key, and each epoch's quote ties it back to the same chip.

TPM 2.0 quotes use classical ECC signatures. That is acceptable because each quote answers a
fresh nonce and is only checked once, within the epoch: a future quantum attacker cannot go back
and forge a quote that was already accepted. The long-lived identity that persists across
epochs is the post-quantum SLH-DSA key.

## Proof of possession

Binding a public key with a quote proves which TPM vouched for it, not that the node holds the
matching private key. Without a further check, an operator could register someone else's
identity key under their own TPM. The node therefore also signs the verifier's nonce with the
identity key (FIPS 205 context string `SHRD-enroll v1`), and the verifier checks that signature
before registering.

Measured in the Phase 1 enrollment prototype on a 2017 laptop CPU (Intel i7-8550U):
SLH-DSA-SHAKE-128s key generation took about 190 ms, signing about 1.4 s and verification about
2 ms. That is acceptable for enrollment and per-epoch duties and supports using ML-DSA for
frequent gossip signatures.

## Operator privacy: ECDAA

An EK is unique per machine, so registering it publicly lets anyone track a laptop across
networks. TPM 2.0 includes ECDAA (Direct Anonymous Attestation) in the TPM 2.0 Library, which
proves "a genuine, allowlisted TPM" without saying which one.

How it would fit:

- An **issuer** checks the EK certificate once (privately) and grants a DAA credential. The
  issuer should itself be a threshold committee so no single party learns the EK-to-node map.
- Nodes sign with a **fixed SHARD basename**, which makes signatures linkable *within* SHARD
  only. That keeps "one identity per TPM" enforceable and lets a slashed TPM be blacklisted by
  its pseudonym, without revealing its EK.

Known concerns to evaluate before adopting it:

- Many firmware TPMs do not implement ECDAA, or implement it inconsistently.
- TPM 2.0 ECDAA uses the BN P-256 curve, whose security is now estimated below 128 bits, and it
  is not post-quantum.
- Published analyses of the TPM 2.0 DAA interface have found weaknesses that require careful
  protocol design around the TPM commands.

## Decision status

<span class="status-decided">Decided</span> SLH-DSA-SHAKE-128s node identity; KMAC256 derivation
with the `SHRD-key v1` label; identity bound to the chip by a quote over its hash.

<span class="status-open">Open</span> ML-DSA for gossip signatures; whether ECDAA ships at launch
or after; who runs the DAA issuer.

<span class="status-trigger">Would change if</span> SLH-DSA signing cost on laptops is too high
for per-epoch duties, in which case ML-DSA takes the frequent signing role and SLH-DSA stays as
the root identity.
