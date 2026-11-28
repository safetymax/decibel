#!/usr/bin/env python3
"""Independent reference implementation for shared test vectors (run: python3 -I tools/gen_vectors.py)."""
import base64, hashlib, hmac, json, os, sys
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives import serialization

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "shared", "vectors")

def pub_of(seed):
    k = Ed25519PrivateKey.from_private_bytes(seed)
    return k, k.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)

def fingerprint(pub):
    return hashlib.sha256(pub).digest()[:16].hex().upper()

def fmt_fp(fp):
    return "-".join(fp[i:i+4] for i in range(0, 32, 4))

def token(pub):
    return "db1-" + base64.b32encode(pub).decode().rstrip("=").lower()

def hkdf(ikm, salt, info, n=32):
    prk = hmac.new(salt, ikm, hashlib.sha256).digest()
    out, t, i = b"", b"", 1
    while len(out) < n:
        t = hmac.new(prk, t + info + bytes([i]), hashlib.sha256).digest(); out += t; i += 1
    return out[:n]

def b64u(b): return base64.urlsafe_b64encode(b).decode().rstrip("=")

def ident():
    vs = []
    for i in range(3):
        seed = bytes([i * 37 + j & 0xff for j in range(32)])
        _, pub = pub_of(seed)
        fp = fingerprint(pub)
        vs.append({"seed": seed.hex(), "pub": pub.hex(), "fingerprint": fp, "formatted": fmt_fp(fp),
                   "token": token(pub)})
    server_fp = vs[0]["fingerprint"]
    master = bytes(range(100, 132))
    persona = hkdf(master, server_fp.encode(), b"decibel-persona-v1")
    _, ppub = pub_of(persona)
    return {"keys": vs, "persona": {"master_seed": master.hex(), "server_fp": server_fp,
            "persona_seed": persona.hex(), "persona_pub": ppub.hex()}}

def lz_bits(d):
    n = 0
    for byte in d:
        if byte == 0: n += 8; continue
        n += 8 - byte.bit_length(); break
    return n

def handshake():
    sk, spub = pub_of(bytes([7] * 32))
    ck, cpub = pub_of(bytes([9] * 32))
    cn, sn = bytes([1] * 32), bytes([2] * 32)
    ssig = sk.sign(b"decibel-server-auth-v1\x00" + cn + sn)
    csig = ck.sign(b"decibel-client-auth-v1\x00" + sn + cn + spub)
    chal = bytes([3] * 32)
    nonce = 0
    while True:
        nb = nonce.to_bytes(16, "big")
        if lz_bits(hashlib.sha256(chal + cpub + nb).digest()) >= 8: break
        nonce += 1
    bad = (0 if nonce else 1).to_bytes(16, "big")
    while lz_bits(hashlib.sha256(chal + cpub + bad).digest()) >= 8:
        bad = (int.from_bytes(bad, "big") + 1).to_bytes(16, "big")
    return {"server_seed": "07" * 32, "server_pub": b64u(spub), "client_seed": "09" * 32, "client_pub": b64u(cpub),
            "client_nonce": b64u(cn), "server_nonce": b64u(sn), "server_sig": b64u(ssig), "client_sig": b64u(csig),
            "pow": {"challenge": b64u(chal), "bits": 8, "nonce": b64u(nb), "bad_nonce": b64u(bad)}}

def canonical(v):
    return json.dumps(v, sort_keys=True, separators=(",", ":"), ensure_ascii=False)

def profiles():
    _, spub = pub_of(bytes(range(32)))
    server_fp = fingerprint(spub)
    k, pub = pub_of(bytes([42] * 32))
    doc = {"v": 1, "server_fp": server_fp, "name": "Max éè 🔥", "bio": "hi <b>there</b>", "accent": "#ff8800",
           "status": "playing", "updated_at": 1763800000000,
           "effect": {"v": 1, "duration_ms": 4000, "loop": True, "trigger": "always",
                      "layers": [{"kind": "frame", "target": "avatar", "color": "#ffd27f", "width": 3, "style": "glow"}]}}
    text = canonical(doc)
    sig = k.sign(b"decibel-profile-v1\x00" + text.encode())
    other = dict(doc, server_fp="0" * 32)
    otext = canonical(other)
    return {"server_fp": server_fp, "seed": "2a" * 32, "pub": b64u(pub), "cases": [
        {"name": "valid", "doc": text, "sig": b64u(sig), "error": None},
        {"name": "rejects profile for other server", "doc": otext, "sig": b64u(k.sign(b"decibel-profile-v1\x00" + otext.encode())), "error": "wrong_server"},
        {"name": "tampered", "doc": text.replace("playing", "hacking"), "sig": b64u(sig), "error": "bad_sig"},
        {"name": "no context", "doc": text, "sig": b64u(k.sign(text.encode())), "error": "bad_sig"},
    ]}

def write(name, obj):
    with open(os.path.join(ROOT, name), "w") as f:
        json.dump(obj, f, indent=2); f.write("\n")

if __name__ == "__main__":
    write("ident.json", ident()); write("handshake.json", handshake()); write("profiles.json", profiles())
    print("vectors written")
