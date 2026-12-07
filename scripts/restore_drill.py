#!/usr/bin/env python3
"""API half of the restore drill (scripts/restore-drill.sh, PLT-038).

  restore_drill.py seed   STATE   first-run setup, sign the admin in, step up,
                                  rotate the signing key, sign in again, and
                                  write the tokens and kids to STATE
  restore_drill.py verify STATE   against the restored server: the seeded admin
                                  signs in with the rotated key, every token
                                  from before the dump still verifies against
                                  the restored JWKS, and the server still
                                  accepts the pre-dump step-up token

Standard library only. CONTROL_API, PUBLIC_API and SETUP_BOOTSTRAP_TOKEN come
from the environment.
"""
import base64
import hashlib
import hmac
import json
import os
import struct
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

CONTROL_API = os.environ.get("CONTROL_API", "http://127.0.0.1:8080/api/v1")
PUBLIC = os.environ.get("PUBLIC_BASE", "http://127.0.0.1:8081")
PUBLIC_API = PUBLIC + "/api/v1"
TENANT = {"name": "drill", "display_name": "Restore drill"}
ADMIN = {"username": "drill-admin", "email": "drill-admin@restore-drill.test", "password": "Restore-Drill-Pass-9!x"}

# DigestInfo prefix of a SHA-256 PKCS#1 v1.5 signature (RFC 8017 §9.2).
SHA256_DIGEST_INFO = bytes.fromhex("3031300d060960864801650304020105000420")


def call(method, url, body=None, headers=None, bearer=None, expect=(200, 201)):
    hdrs = {"Accept": "application/json", **(headers or {})}
    data = None
    if body is not None:
        data = json.dumps(body).encode()
        hdrs["Content-Type"] = "application/json"
    if bearer:
        hdrs["Authorization"] = "Bearer " + bearer
    req = urllib.request.Request(url, data=data, method=method, headers=hdrs)
    try:
        with urllib.request.urlopen(req, timeout=30) as res:
            status, raw = res.status, res.read()
    except urllib.error.HTTPError as e:
        status, raw = e.code, e.read()
    if status not in expect:
        raise SystemExit(f"{method} {url}: HTTP {status}: {raw[:500]!r}")
    return json.loads(raw) if raw else {}


def data(envelope):
    return envelope.get("data", envelope)


def totp(secret_b32, step):
    key = base64.b32decode(secret_b32.upper() + "=" * (-len(secret_b32) % 8))
    mac = hmac.new(key, struct.pack(">Q", step), hashlib.sha1).digest()
    offset = mac[-1] & 0x0F
    return "%06d" % ((struct.unpack(">I", mac[offset:offset + 4])[0] & 0x7FFFFFFF) % 1000000)


def b64d(s):
    return base64.urlsafe_b64decode(s + "=" * (-len(s) % 4))


def kid_of(token):
    return json.loads(b64d(token.split(".")[0]))["kid"]


def verify_rs256(token, jwks):
    """True when token's RS256 signature verifies with the JWKS key it names."""
    head, payload, sig = token.split(".")
    header = json.loads(b64d(head))
    if header.get("alg") != "RS256":
        return False
    key = next((k for k in jwks["keys"] if k.get("kid") == header.get("kid")), None)
    if key is None:
        return False
    n = int.from_bytes(b64d(key["n"]), "big")
    e = int.from_bytes(b64d(key["e"]), "big")
    size = (n.bit_length() + 7) // 8
    em = pow(int.from_bytes(b64d(sig), "big"), e, n).to_bytes(size, "big")
    digest = SHA256_DIGEST_INFO + hashlib.sha256(f"{head}.{payload}".encode()).digest()
    return hmac.compare_digest(em, b"\x00\x01" + b"\xff" * (size - len(digest) - 3) + b"\x00" + digest)


def console_client_id():
    console = data(call("GET", PUBLIC_API + "/client/console?tenant_id=" + urllib.parse.quote(TENANT["name"])))
    return console["client_id"]


def next_totp(state):
    """A code for a time step the server has not seen: it refuses a step twice."""
    step = max(state["last_step"] + 1, int(time.time()) // 30 - 1)
    while step > int(time.time()) // 30 + 1:  # outside the +-1 skew window yet
        time.sleep(1)
    state["last_step"] = step
    return totp(state["totp_secret"], step)


def login(client_id, state=None):
    """Password sign-in, with the TOTP second step once the admin has enrolled."""
    query = "?client_id=" + urllib.parse.quote(client_id)
    out = data(call("POST", PUBLIC_API + "/login" + query,
                    {"username": ADMIN["username"], "password": ADMIN["password"]}))
    if out.get("mfa_required"):
        out = data(call("POST", PUBLIC_API + "/login/mfa/verify" + query,
                        {"mfa_challenge_token": out["mfa_challenge_token"], "method": "totp",
                         "code": next_totp(state)}))
    return out["access_token"]


def jwks():
    return call("GET", PUBLIC + "/.well-known/jwks.json")


def seed(state_path):
    setup = {"X-Setup-Token": os.environ["SETUP_BOOTSTRAP_TOKEN"]}
    call("POST", CONTROL_API + "/setup/create_tenant", TENANT, setup)
    call("POST", CONTROL_API + "/setup/create_admin", ADMIN, setup)
    client_id = console_client_id()
    env_signed = login(client_id)

    # Rotation needs acr=2: enrol TOTP, then step up. Two distinct steps inside
    # the skew window: the server refuses a step twice.
    enrol = data(call("POST", PUBLIC_API + "/mfa/totp/enroll", {}, bearer=env_signed))
    step = int(time.time()) // 30
    call("POST", PUBLIC_API + "/mfa/totp/verify", {"code": totp(enrol["secret"], step - 1)}, bearer=env_signed)
    challenge = data(call("POST", PUBLIC_API + "/mfa/step-up/challenge", {}, bearer=env_signed))
    stepped = data(call("POST", PUBLIC_API + "/mfa/step-up/verify",
                        {"challenge_token": challenge["challenge_token"], "method": "totp",
                         "code": totp(enrol["secret"], step)}, bearer=env_signed))["access_token"]

    # A rotated key's private half is stored sealed with APP_ENCRYPTION_KEY:
    # the restore must bring the matching key back for it to sign again.
    call("POST", CONTROL_API + "/oauth/signing-keys/rotate", {}, bearer=stepped)
    state = {"totp_secret": enrol["secret"], "last_step": step}
    rotated_signed = login(client_id, state)
    state.update({
        "env_kid": kid_of(env_signed),
        "rotated_kid": kid_of(rotated_signed),
        "tokens": {"env_signed": env_signed, "stepped_up": stepped, "rotated_signed": rotated_signed},
    })
    if state["env_kid"] == state["rotated_kid"]:
        raise SystemExit("rotation did not change the signing key")
    with open(state_path, "w") as f:
        json.dump(state, f)
    print(f"✓ seeded {ADMIN['username']}; env key {state['env_kid']}, rotated key {state['rotated_kid']}")


def verify(state_path):
    with open(state_path) as f:
        state = json.load(f)
    failures = []

    fresh = login(console_client_id(), state)
    if kid_of(fresh) != state["rotated_kid"]:
        failures.append(f"the restored server signs with {kid_of(fresh)}, not the rotated key {state['rotated_kid']}: "
                        "was the database restored without its APP_ENCRYPTION_KEY?")
    keys = jwks()
    for name, token in {**state["tokens"], "after_restore": fresh}.items():
        if not verify_rs256(token, keys):
            failures.append(f"{name} (kid {kid_of(token)}) does not verify against the restored JWKS")
    # The server itself still accepts a token issued before the dump.
    call("GET", CONTROL_API + "/oauth/signing-keys", bearer=state["tokens"]["stepped_up"])

    if failures:
        raise SystemExit("restore drill FAILED:\n  " + "\n  ".join(failures))
    print(f"✓ {ADMIN['username']} signs in after the restore; {len(state['tokens']) + 1} tokens verify "
          f"against the restored JWKS ({len(keys['keys'])} keys)")


if __name__ == "__main__":
    if len(sys.argv) != 3 or sys.argv[1] not in ("seed", "verify"):
        raise SystemExit(__doc__)
    {"seed": seed, "verify": verify}[sys.argv[1]](sys.argv[2])
