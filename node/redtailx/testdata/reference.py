"""Independent reference implementation of RedTail-X v1, used to generate vectors.json.

Written separately from the Go code, from the specification in docs/data-availability.md:
GF(2^8) with polynomial 0x11D (multiplication done bit by bit here, not with log tables),
a systematic 4+2 Cauchy generator, a SHAKE256 chunk Merkle tree that carries odd nodes up,
and the manifest encoding.

    python -I reference.py > vectors.json
"""
import hashlib
import json

K, M, N, CHUNK = 4, 2, 6, 1024
POLY = 0x11D


def gf_mul(a: int, b: int) -> int:
    """Carry-less multiply then reduce modulo POLY, bit by bit."""
    r = 0
    while b:
        if b & 1:
            r ^= a
        b >>= 1
        a <<= 1
        if a & 0x100:
            a ^= POLY
    return r


def gf_inv(a: int) -> int:
    # a^254 = a^-1 in GF(2^8)
    r, e, base = 1, 254, a
    while e:
        if e & 1:
            r = gf_mul(r, base)
        base = gf_mul(base, base)
        e >>= 1
    return r


PARITY = [[gf_inv((K + i) ^ j) for j in range(K)] for i in range(M)]


def shake(*parts: bytes) -> bytes:
    h = hashlib.shake_256()
    for p in parts:
        h.update(p)
    return h.digest(32)


def encode(data: bytes) -> list[bytes]:
    size = (len(data) + K - 1) // K
    padded = data + bytes(K * size - len(data))
    shards = [padded[i * size:(i + 1) * size] for i in range(K)]
    for i in range(M):
        p = bytearray(size)
        for j in range(K):
            c = PARITY[i][j]
            for b in range(size):
                p[b] ^= gf_mul(c, shards[j][b])
        shards.append(bytes(p))
    return shards


def merkle_levels(shard: bytes) -> list[list[bytes]]:
    n = (len(shard) + CHUNK - 1) // CHUNK
    if n == 0:
        return []
    lvl = [shake(b"SHRD-rtx-leaf v1", i.to_bytes(4, "big"), shard[i * CHUNK:(i + 1) * CHUNK]) for i in range(n)]
    out = [lvl]
    while len(lvl) > 1:
        nxt = []
        for i in range(0, len(lvl), 2):
            nxt.append(shake(b"SHRD-rtx-node v1", lvl[i], lvl[i + 1]) if i + 1 < len(lvl) else lvl[i])
        out.append(nxt)
        lvl = nxt
    return out


def root(shard: bytes) -> bytes:
    lv = merkle_levels(shard)
    return lv[-1][0] if lv else shake(b"SHRD-rtx-empty v1")


def prove(shard: bytes, index: int) -> list[str]:
    sibs, i = [], index
    for lvl in merkle_levels(shard):
        if len(lvl) == 1:
            break
        if (i ^ 1) < len(lvl):
            sibs.append(lvl[i ^ 1].hex())
        i //= 2
    return sibs


def manifest_id(data_len: int, shard_size: int, roots: list[bytes]) -> bytes:
    b = b"SHRD-rtx-manifest v1" + bytes([1, K, M]) + data_len.to_bytes(8, "big")
    b += shard_size.to_bytes(4, "big") + CHUNK.to_bytes(4, "big") + b"".join(roots)
    return shake(b)


def payload(name: str, n: int) -> bytes:
    h = hashlib.shake_256()
    h.update(b"SHRD-rtx-vector " + name.encode())
    return h.digest(n)


def vector(name: str, data: bytes, proof_shard: int | None = None, proof_index: int | None = None) -> dict:
    shards = encode(data)
    roots = [root(s) for s in shards]
    v = {
        "name": name,
        "data_hex": data.hex() if len(data) <= 64 else None,
        "data_shake": {"label": name, "len": len(data)} if len(data) > 64 else None,
        "shard_size": len(shards[0]),
        "shard_sha256": [hashlib.sha256(s).hexdigest() for s in shards],
        "shard_roots": [r.hex() for r in roots],
        "manifest_id": manifest_id(len(data), len(shards[0]), roots).hex(),
    }
    if len(data) <= 64:
        v["shards_hex"] = [s.hex() for s in shards]
    if proof_shard is not None:
        v["proof"] = {"shard": proof_shard, "index": proof_index, "siblings": prove(shards[proof_shard], proof_index)}
    return v


def main() -> None:
    vectors = [
        vector("empty", b""),
        vector("one-byte", b"\x5a"),
        vector("ascii", b"Every mountain is made of shards."),
        vector("byte-ramp-64", bytes(range(64))),
        vector("chunks-5000", payload("chunks-5000", 5000), proof_shard=5, proof_index=1),
        vector("chunks-20483", payload("chunks-20483", 20483), proof_shard=2, proof_index=4),
    ]
    field = {"poly": POLY, "inv": [0] + [gf_inv(a) for a in range(1, 256)],
             "parity_matrix": PARITY}
    print(json.dumps({"version": 1, "field": field, "vectors": vectors}, indent=1))


if __name__ == "__main__":
    main()
