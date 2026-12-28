"""Seeds the CI stack (compose.yml) through its real API, for the nightly DAST
and load jobs (TST-024 cases 1-2, TST-026 cases 3, 5, 6, 9).

Runs as the compose `seed` tool, standard library only, and reuses the HTTP and
TOTP helpers of the conformance runner (tests/conformance/conformance.py):

1. first-run setup with X-Setup-Token: tenant and admin (generated password);
2. the admin enrols TOTP and steps up (management writes need acr=2); the
   tenant's access-token lifetime and step-up window are raised to their 60-min
   maximum so one admin token lasts the whole ZAP API scan;
3. two users (password logins; the OAuth flows, whose refresh chains must not
   lose their session to the login user's session cap), a public SPA client
   (code + PKCE, no consent, refresh tokens),
   an m2m client, and an IAM service with its own m2m client for the PDP;
4. one refresh token per refresh VU, minted through the code flow.

Writes .run/seed.env (KEY=value, the variables the k6 scripts and pdp_ghz.sh
read), .run/admin.token (the control-plane API scan) and .run/user.token (a
dedicated user for the data-plane API scan, whose self-service routes end its
session). Every credential is generated for this run. `seed.py refresh` mints new admin and
service tokens and refresh chains later (TST-030: the scale seed outlasts them).
"""

import base64
import hashlib
import json
import os
import re
import secrets
import sys
import time
import urllib.parse

sys.path.insert(0, "/conformance")
import conformance as c  # noqa: E402  call(), data(), totp(), wait_until()

RUN = "/stack/.run"
CONTROL = "http://auth:8080/api/v1"  # setup and management: the internal plane
PUBLIC = "https://api.stack.test/api/v1"
REDIRECT = "https://app.stack.test/callback"
REFRESH_VUS = int(os.environ.get("REFRESH_VUS", "5"))


def password():
    return "Ci-" + secrets.token_urlsafe(18) + "-9!"


def read_env(path):
    with open(path) as f:
        return dict(line.rstrip("\n").split("=", 1) for line in f if "=" in line and not line.startswith("#"))


def step_up(acr1, secret, step):
    challenge = c.data(c.call("POST", PUBLIC + "/mfa/step-up/challenge", {}, bearer=acr1))
    up = c.data(c.call("POST", PUBLIC + "/mfa/step-up/verify",
                       {"challenge_token": challenge["challenge_token"], "method": "totp",
                        "code": c.totp(secret, step)}, bearer=acr1))
    return up["access_token"]


def admin_token(console_id, admin):
    """Login, TOTP enrolment, step-up; returns (acr=2 token, TOTP secret, last step used)."""
    acr1 = c.data(c.call("POST", f"{PUBLIC}/login?client_id={console_id}",
                         {"username": admin["username"], "password": admin["password"]}))["access_token"]
    secret = c.data(c.call("POST", PUBLIC + "/mfa/totp/enroll", {}, bearer=acr1))["secret"]
    step = int(time.time()) // 30
    # Two distinct steps inside the +/-1 skew window: the server refuses a step twice.
    c.call("POST", PUBLIC + "/mfa/totp/verify", {"code": c.totp(secret, step - 1)}, bearer=acr1)
    return step_up(acr1, secret, step), secret, step


def relogin(console_id, admin, secret, last_step):
    """A fresh acr=2 token after a policy change; a TOTP step is never reused."""
    while int(time.time()) // 30 <= last_step:
        time.sleep(1)
    step = int(time.time()) // 30
    acr1 = c.data(c.call("POST", f"{PUBLIC}/login?client_id={console_id}",
                         {"username": admin["username"], "password": admin["password"]}))
    # With TOTP enrolled, login may answer an MFA challenge instead of a token.
    if "access_token" in acr1:
        return step_up(acr1["access_token"], secret, step)
    up = c.data(c.call("POST", f"{PUBLIC}/login/mfa/verify?client_id={console_id}",
                       {"mfa_challenge_token": acr1["mfa_challenge_token"], "method": "totp",
                        "code": c.totp(secret, step)}))
    return up["access_token"]  # the TOTP-verified sign-in is acr=2


def put_setting(op, name, changes):
    current = c.data(c.call("GET", f"{CONTROL}/security-settings/{name}", bearer=op))
    c.call("PUT", f"{CONTROL}/security-settings/{name}", {**current, **changes}, bearer=op)


def make_user(op, name):
    """An active user with a permanent password, a verified email and a profile."""
    user = {"username": name, "email": f"{name}@stack.test", "password": password()}
    uid = c.data(c.call("POST", CONTROL + "/users", {**user, "password": password(), "status": "active"}, bearer=op))["user_id"]
    # An admin-set password is temporary; set the permanent one (history forbids reuse).
    c.call("PUT", f"{CONTROL}/users/{uid}/password", {"password": user["password"], "temporary": False}, bearer=op)
    c.call("PATCH", f"{CONTROL}/users/{uid}/verify-email", {}, bearer=op)
    c.call("POST", f"{CONTROL}/users/{uid}/profiles", {"first_name": "Load", "last_name": name,
                                                      "display_name": name, "language": "en"}, bearer=op)
    return user


def client(op, idp, name, ctype, config, uris=(), fields=None):
    out = c.data(c.call("POST", CONTROL + "/clients", {
        "name": name, "display_name": name, "client_type": ctype, "domain": "app.stack.test",
        "status": "active", "config": config, "identity_provider_id": idp, **(fields or {})}, bearer=op))
    for typ, uri in uris:
        c.call("POST", f"{CONTROL}/clients/{out['client']['client_id']}/uris", {"uri": uri, "type": typ}, bearer=op)
    return out["client"]["identifier"], (out.get("credentials") or {}).get("client_secret", "")


def code_flow(user_token, spa_id, scope):
    """The authorize + token exchange oauth_code_introspect_load.js runs; returns the token response."""
    verifier = base64.urlsafe_b64encode(secrets.token_bytes(32)).rstrip(b"=").decode()
    challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).rstrip(b"=").decode()
    q = urllib.parse.urlencode({"response_type": "code", "client_id": spa_id, "redirect_uri": REDIRECT,
                                "scope": scope, "state": secrets.token_urlsafe(8),
                                "code_challenge": challenge, "code_challenge_method": "S256"})
    redirect = c.data(c.call("GET", f"{PUBLIC}/oauth/authorize?{q}", bearer=user_token))["redirect_uri"]
    code = urllib.parse.unquote(re.search(r"[?&]code=([^&]+)", redirect).group(1))
    return c.call("POST", PUBLIC + "/oauth/token", {
        "grant_type": "authorization_code", "code": code, "redirect_uri": REDIRECT,
        "client_id": spa_id, "code_verifier": verifier}, form=True)


def remint():
    """TST-030: mint fresh admin and service tokens and refresh chains for a stack
    seeded hours ago (the scale seed outlasts the 60-minute access tokens and the
    30-minute idle session the chains hang off). Reads .run/relogin.json, which
    main() writes; rewrites admin.token and the ADMIN_TOKEN, SERVICE_TOKEN and
    REFRESH_TOKENS lines of seed.env."""
    with open(RUN + "/relogin.json") as f:
        saved = json.load(f)
    op = relogin(saved["console_id"], saved["admin"], saved["totp_secret"], saved["last_step"])
    basic = base64.b64encode(f"{saved['svc_id']}:{saved['svc_secret']}".encode()).decode()
    service_token = c.call("POST", PUBLIC + "/oauth/token", {"grant_type": "client_credentials"},
                           headers={"Authorization": "Basic " + basic}, form=True)["access_token"]
    # The refresh chains hang off a browser session that idles out after 30 minutes.
    oauth_user = saved["oauth_user"]
    user_token = c.data(c.call("POST", f"{PUBLIC}/login?client_id={saved['console_id']}",
                               {"username": oauth_user["username"], "password": oauth_user["password"]}))["access_token"]
    chains = [code_flow(user_token, saved["spa_id"], "openid offline_access")["refresh_token"] for _ in range(REFRESH_VUS)]
    env = read_env(RUN + "/seed.env")
    env.update({"ADMIN_TOKEN": op, "SERVICE_TOKEN": service_token, "REFRESH_TOKENS": ",".join(chains)})
    with open(RUN + "/seed.env", "w") as f:
        f.writelines(f"{k}={v}\n" for k, v in env.items())
    with open(RUN + "/admin.token", "w") as f:
        f.write(op)
    print(f"✓ refreshed ADMIN_TOKEN, SERVICE_TOKEN and {len(chains)} refresh chains")


def main():
    if sys.argv[1:] == ["refresh"]:
        remint()
        return
    token = read_env(RUN + "/auth.env")["SETUP_BOOTSTRAP_TOKEN"]
    status = c.wait_until("the setup API", lambda: c.data(c.call("GET", CONTROL + "/setup/status")))
    if status.get("is_tenant_setup"):
        raise SystemExit("the stack is already set up: `docker compose down -v` and rerun up.sh")
    setup = {"X-Setup-Token": token}
    admin = {"username": "admin", "email": "admin@stack.test", "password": password()}
    tenant = c.data(c.call("POST", CONTROL + "/setup/create_tenant", {"name": "stack", "display_name": "CI stack"}, setup))
    c.call("POST", CONTROL + "/setup/create_admin", admin, setup)
    console_id = c.data(c.call("GET", f"{PUBLIC}/client/console?tenant_id={tenant['name']}"))["client_id"]
    op, secret, step = admin_token(console_id, admin)

    # One admin token must outlive the API scan: both windows to their maximum.
    # MAX_CONCURRENT_SESSIONS (the scale job, TST-030): one VU per concurrent code flow
    # signs the same user in, which the default cap of 5 would revoke.
    sessions = {"max_concurrent_sessions": int(os.environ["MAX_CONCURRENT_SESSIONS"])} if "MAX_CONCURRENT_SESSIONS" in os.environ else {}
    put_setting(op, "session", {"access_token_ttl_minutes": 60, **sessions})
    put_setting(op, "mfa", {"step_up_ttl_minutes": 60})
    op = relogin(console_id, admin, secret, step)

    idps = c.data(c.call("GET", CONTROL + "/identity_providers?limit=10", bearer=op))
    idp = next(p for p in idps["rows"] if p.get("is_default") or p.get("is_system"))["identity_provider_id"]

    user, oauth_user = make_user(op, "load-user"), make_user(op, "load-oauth")

    spa_id, _ = client(op, idp, "load-spa", "spa", {
        "grant_types": ["authorization_code", "refresh_token"], "token_endpoint_auth_method": "none",
        "allowed_scopes": ["openid", "profile", "email", "offline_access"],
        "require_pkce": True, "require_consent": False}, uris=[("redirect_uri", REDIRECT)])
    m2m_id, m2m_secret = client(op, idp, "load-m2m", "m2m", {
        "grant_types": ["client_credentials"], "token_endpoint_auth_method": "client_secret_basic",
        "allowed_scopes": ["load:read"]})

    service = c.data(c.call("POST", CONTROL + "/services/", {
        "name": "load-pdp", "display_name": "Load PDP", "description": "PDP benchmark (TST-026 case 6)",
        "version": "v1", "status": "active"}, bearer=op))
    service_uuid = service["service_id"]
    svc_id, svc_secret = client(op, idp, "load-pdp-client", "m2m", {
        "grant_types": ["client_credentials"], "token_endpoint_auth_method": "client_secret_basic",
        "allowed_scopes": ["load:read"]},
        fields={"service_id": service_uuid})
    basic = base64.b64encode(f"{svc_id}:{svc_secret}".encode()).decode()
    service_token = c.call("POST", PUBLIC + "/oauth/token", {"grant_type": "client_credentials"},
                           headers={"Authorization": "Basic " + basic}, form=True)["access_token"]

    user_token = c.data(c.call("POST", f"{PUBLIC}/login?client_id={console_id}",
                               {"username": oauth_user["username"], "password": oauth_user["password"]}))["access_token"]
    refresh = [code_flow(user_token, spa_id, "openid offline_access")["refresh_token"] for _ in range(REFRESH_VUS)]

    env = {
        "BASE_PUBLIC": "https://api.stack.test", "BASE_PRIVATE": "http://auth:8080",
        "CLIENT_ID": console_id, "LOGIN_CLIENT_ID": console_id, "ADMIN_TOKEN": op,
        "TEST_EMAIL": user["username"], "TEST_PASSWORD": user["password"],
        "USERNAME": oauth_user["username"], "PASSWORD": oauth_user["password"],
        "SPA_CLIENT_ID": spa_id, "REDIRECT_URI": REDIRECT, "REFRESH_TOKENS": ",".join(refresh),
        "M2M_CLIENT_ID": m2m_id, "M2M_CLIENT_SECRET": m2m_secret,
        "SERVICE_UUID": service_uuid, "SERVICE_TOKEN": service_token,
    }
    with open(RUN + "/seed.env", "w") as f:
        f.writelines(f"{k}={v}\n" for k, v in env.items())
    with open(RUN + "/admin.token", "w") as f:
        f.write(op)
    # What remint() needs; generated for this run, in the git-ignored .run/.
    with open(RUN + "/relogin.json", "w") as f:
        json.dump({"console_id": console_id, "admin": admin, "totp_secret": secret, "last_step": step,
                   "svc_id": svc_id, "svc_secret": svc_secret, "oauth_user": oauth_user, "spa_id": spa_id}, f)
    scan_user = make_user(op, "zap-user")
    with open(RUN + "/user.token", "w") as f:
        f.write(c.data(c.call("POST", f"{PUBLIC}/login?client_id={console_id}",
                              {"username": scan_user["username"], "password": scan_user["password"]}))["access_token"])
    print(f"✓ seeded tenant {tenant['name']}: admin (acr=2), load-user, load-oauth, zap-user, load-spa, load-m2m, "
          f"service load-pdp, {len(refresh)} refresh chains")


if __name__ == "__main__":
    main()
