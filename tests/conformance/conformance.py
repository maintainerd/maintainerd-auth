"""OpenID conformance run for maintainerd-auth (TST-016).

Runs inside the compose network (the `runner` service, standard library only):

1. seeds the OP through its real API: first-run setup with X-Setup-Token, the
   admin's TOTP enrolment and step-up (management writes need acr=2), the
   relying-party clients and an end user;
2. creates every plan in plans.json on the suite's REST API and runs its
   modules one at a time (static clients share one alias);
3. writes results/junit.xml, results/summary.json and each plan's HTML export,
   and exits 1 on any FAILED or unfinished module, or a WARNING that
   warnings-allowlist.json does not justify. A FAILED module listed in
   expected-failures.json (a known OP gap with its ticket) does not fail the run.

Usage: conformance.py [--plan <plan name>]...
"""

import base64
import hashlib
import hmac
import json
import math
import os
import secrets
import string
import struct
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from xml.sax.saxutils import escape, quoteattr

HERE = os.path.dirname(os.path.abspath(__file__))
RUN = os.path.join(HERE, ".run")
RESULTS = os.path.join(HERE, "results")

ISSUER = "https://op.conformance.test"
PUBLIC_API = ISSUER + "/api/v1"
CONTROL_API = "http://auth:8080/api/v1"  # setup and management: the internal plane
SUITE = "https://suite.conformance.test"
ALIAS = "maintainerd"
SUITE_ALIAS_BASE = f"{SUITE}/test/a/{ALIAS}"

ADMIN = {"username": "admin", "email": "admin@conformance.test", "password": "Conformance-Admin-Pass-9!"}
END_USER = {"username": "conformance-user", "email": "conformance-user@conformance.test",
            "password": "Oidf-Suite-Pass-7!x"}
MODULE_TIMEOUT = int(os.environ.get("CONFORMANCE_MODULE_TIMEOUT", "300"))


class APIError(Exception):
    pass


def call(method, url, body=None, headers=None, bearer=None, form=False, expect=(200, 201)):
    hdrs = {"Accept": "application/json"}
    data = None
    if body is not None:
        if form:
            data = urllib.parse.urlencode(body).encode()
            hdrs["Content-Type"] = "application/x-www-form-urlencoded"
        else:
            data = json.dumps(body).encode()
            hdrs["Content-Type"] = "application/json"
    if bearer:
        hdrs["Authorization"] = "Bearer " + bearer
    hdrs.update(headers or {})
    req = urllib.request.Request(url, data=data, method=method, headers=hdrs)
    try:
        with urllib.request.urlopen(req, timeout=60) as res:
            status, raw = res.status, res.read()
    except urllib.error.HTTPError as e:
        status, raw = e.code, e.read()
    if status not in expect:
        raise APIError(f"{method} {url} -> {status}: {raw[:500].decode(errors='replace')}")
    if not raw:
        return {}
    try:
        return json.loads(raw)
    except ValueError:
        return raw


def data(envelope):
    """The `data` member of the auth API's standard envelope."""
    return envelope["data"] if isinstance(envelope, dict) and "data" in envelope else envelope


def wait_until(what, probe, timeout=300):
    deadline = time.time() + timeout
    while True:
        try:
            return probe()
        except Exception as e:  # noqa: BLE001 - any failure means "not ready yet"
            if time.time() > deadline:
                raise SystemExit(f"timed out waiting for {what}: {e}")
            time.sleep(3)


# ── TOTP (RFC 6238) and an RSA key, standard library only ────────────────────

def totp(secret_b32, step):
    key = base64.b32decode(secret_b32.upper() + "=" * (-len(secret_b32) % 8))
    mac = hmac.new(key, struct.pack(">Q", step), hashlib.sha1).digest()
    off = mac[-1] & 0x0F
    return "%06d" % ((struct.unpack(">I", mac[off:off + 4])[0] & 0x7FFFFFFF) % 1_000_000)


def _probable_prime(bits):
    while True:
        n = secrets.randbits(bits) | (1 << (bits - 1)) | 1
        if all(n % p for p in (3, 5, 7, 11, 13, 17, 19, 23, 29, 31, 37)) and _miller_rabin(n):
            return n


def _miller_rabin(n, rounds=40):
    d, r = n - 1, 0
    while d % 2 == 0:
        d, r = d // 2, r + 1
    for _ in range(rounds):
        x = pow(secrets.randbelow(n - 3) + 2, d, n)
        if x in (1, n - 1):
            continue
        for _ in range(r - 1):
            x = pow(x, 2, n)
            if x == n - 1:
                break
        else:
            return False
    return True


def rsa_jwk(kid, alg="RS256"):
    """A 2048-bit RSA private JWK for the private_key_jwt clients (FAPI 2.0 needs PS256)."""
    e = 65537
    while True:
        p, q = _probable_prime(1024), _probable_prime(1024)
        phi = (p - 1) * (q - 1)
        if p != q and math.gcd(e, phi) == 1 and (p * q).bit_length() == 2048:
            break
    d = pow(e, -1, phi)

    def b64(i):
        return base64.urlsafe_b64encode(i.to_bytes((i.bit_length() + 7) // 8, "big")).rstrip(b"=").decode()

    return {"kty": "RSA", "kid": kid, "use": "sig", "alg": alg, "n": b64(p * q), "e": b64(e), "d": b64(d),
            "p": b64(p), "q": b64(q), "dp": b64(d % (p - 1)), "dq": b64(d % (q - 1)), "qi": b64(pow(q, -1, p))}


def public_jwk(jwk):
    return {k: jwk[k] for k in ("kty", "kid", "use", "alg", "n", "e")}


# ── Seeding through the real API ─────────────────────────────────────────────

def seed():
    path = os.path.join(RUN, "seed.json")
    status = data(call("GET", CONTROL_API + "/setup/status"))
    if status.get("is_setup_complete") and os.path.exists(path):
        print("• OP already seeded; reusing .run/seed.json")
        with open(path) as f:
            return json.load(f)
    if status.get("is_tenant_setup"):
        raise SystemExit("the OP is set up but .run/seed.json is missing: `docker compose down -v` and rerun")

    token = read_env(os.path.join(RUN, "auth.env"))["SETUP_BOOTSTRAP_TOKEN"]
    setup = {"X-Setup-Token": token}
    tenant = data(call("POST", CONTROL_API + "/setup/create_tenant",
                       {"name": "conformance", "display_name": "Conformance"}, setup))
    call("POST", CONTROL_API + "/setup/create_admin", ADMIN, setup)
    console = data(call("GET", PUBLIC_API + "/client/console?tenant_id=" + urllib.parse.quote(tenant["name"])))
    op = admin_step_up(console["client_id"])
    print("✓ setup done; admin stepped up to acr=2")

    # PKCE is required by default by both the tenant policy and each client
    # (RFC 9700); the OIDC certification profiles send none, so this tenant and
    # its confidential clients opt out as an operator can (public clients stay
    # forced). The PKCE module still runs.
    token_policy = data(call("GET", CONTROL_API + "/security-settings/token", bearer=op))
    call("PUT", CONTROL_API + "/security-settings/token", {**token_policy, "require_pkce": False}, bearer=op)

    idps = data(call("GET", CONTROL_API + "/identity_providers?limit=10", bearer=op))
    idp = next(p for p in idps["rows"] if p.get("is_default") or p.get("is_system"))["identity_provider_id"]

    user = data(call("POST", CONTROL_API + "/users", {
        "username": END_USER["username"], "email": END_USER["email"],
        "password": "Tmp-" + secrets.token_urlsafe(12) + "-9!", "status": "active"}, bearer=op))
    # An admin-created password is temporary (and history forbids reusing
    # it); set the permanent one so the browser signs in without a forced change.
    call("PUT", f"{CONTROL_API}/users/{user['user_id']}/password",
         {"password": END_USER["password"], "temporary": False}, bearer=op)
    # The tenant requires a verified email at sign-in; the operator vouches for it.
    call("PATCH", f"{CONTROL_API}/users/{user['user_id']}/verify-email", {}, bearer=op)
    # Without a profile the hosted login stops at "complete your profile"; it
    # also carries the claims the profile scope returns.
    call("POST", f"{CONTROL_API}/users/{user['user_id']}/profiles", {
        "first_name": "Ada", "last_name": "Lovelace", "display_name": "Ada Lovelace", "gender": "female",
        "birthdate": "1990-12-10", "timezone": "Europe/London", "language": "en"}, bearer=op)

    # Back-channel logout goes to every RP of the ended session that registered
    # a URI, so only this client has one: the other logout plan expects none.
    bcl = {"backchannel_logout_uri": SUITE_ALIAS_BASE + "/backchannel_logout",
           "backchannel_logout_session_required": True}
    # FAPI 2.0 SP: PKCE S256 and DPoP-bound tokens are mandatory (5.3.2.2-5,
    # 5.3.2.1-5), and ID tokens must use PS256, ES256 or EdDSA (5.4-1).
    fapi = {"fields": {"dpop_required": True},
            "config": {"require_pkce": True, "id_token_signed_response_alg": "PS256",
                       "allowed_scopes": ["openid", "profile"]}}
    seeded = {"user": END_USER}
    for name, method, extra in (
        ("secret", "client_secret_basic", {}),
        ("secret2", "client_secret_basic", {}),
        ("pkjwt", "private_key_jwt", {"jwk": rsa_jwk("conformance-1")}),
        ("pkjwt2", "private_key_jwt", {"jwk": rsa_jwk("conformance-2")}),
        ("bcl", "client_secret_basic", {"fields": bcl}),
        ("fapi", "private_key_jwt", {"jwk": rsa_jwk("conformance-fapi-1", "PS256"), **fapi}),
        ("fapi2", "private_key_jwt", {"jwk": rsa_jwk("conformance-fapi-2", "PS256"), **fapi}),
    ):
        seeded[name] = register_client(op, idp, name, method, extra.get("jwk"),
                                       extra.get("config"), extra.get("fields"))
    os.makedirs(RUN, exist_ok=True)
    with open(path, "w") as f:
        json.dump(seeded, f, indent=2)
    print("✓ seeded", ", ".join(k for k in seeded if k != "user"), "and", END_USER["username"])
    return seeded


def admin_step_up(console_client_id):
    """Management writes need acr=2: enrol TOTP for the admin, then step up."""
    login = data(call("POST", PUBLIC_API + "/login?client_id=" + urllib.parse.quote(console_client_id),
                      {"username": ADMIN["username"], "password": ADMIN["password"]}))
    acr1 = login["access_token"]
    enrol = data(call("POST", PUBLIC_API + "/mfa/totp/enroll", {}, bearer=acr1))
    step = int(time.time()) // 30
    # Two distinct steps inside the ±1 skew window: the server refuses a step twice.
    call("POST", PUBLIC_API + "/mfa/totp/verify", {"code": totp(enrol["secret"], step - 1)}, bearer=acr1)
    challenge = data(call("POST", PUBLIC_API + "/mfa/step-up/challenge", {}, bearer=acr1))
    up = data(call("POST", PUBLIC_API + "/mfa/step-up/verify",
                   {"challenge_token": challenge["challenge_token"], "method": "totp",
                    "code": totp(enrol["secret"], step)}, bearer=acr1))
    return up["access_token"]


def register_client(op, idp, name, method, jwk, config_extra=None, fields=None):
    config = {"grant_types": ["authorization_code", "refresh_token"], "token_endpoint_auth_method": method,
              "allowed_scopes": ["openid", "profile", "email", "address", "phone", "offline_access"],
              "require_pkce": False,  # with the tenant policy; see seed()
              **(config_extra or {})}
    if jwk:
        config["jwks"] = {"keys": [public_jwk(jwk)]}
    out = data(call("POST", CONTROL_API + "/clients", {
        "name": f"conformance-{name}", "display_name": f"Conformance {name}", "client_type": "traditional",
        "domain": "suite.conformance.test", "status": "active", "config": config, "identity_provider_id": idp,
        **(fields or {}),
    }, bearer=op))
    client = out["client"]
    for typ, uri in (("redirect_uri", SUITE_ALIAS_BASE + "/callback"),
                     # The FAPI modules' second client uses a redirect_uri with a query.
                     ("redirect_uri", SUITE_ALIAS_BASE + "/callback?dummy1=lorem&dummy2=ipsum"),
                     ("logout_uri", SUITE_ALIAS_BASE + "/post_logout_redirect")):
        call("POST", f"{CONTROL_API}/clients/{client['client_id']}/uris", {"uri": uri, "type": typ}, bearer=op)
    reg = {"client_id": client["identifier"]}
    if method.startswith("client_secret"):
        reg["client_secret"] = out["credentials"]["client_secret"]
    if jwk:
        reg["jwks"] = {"keys": [jwk]}
    return reg


def read_env(path):
    out = {}
    with open(path) as f:
        for line in f:
            if "=" in line and not line.startswith("#"):
                k, v = line.rstrip("\n").split("=", 1)
                out[k] = v.strip('"')
    return out


# ── The suite's REST API ─────────────────────────────────────────────────────

def render_config(config_file, seeded):
    values = {"ISSUER": ISSUER, "ALIAS": ALIAS, "USER": seeded["user"]["username"],
              "PASSWORD": seeded["user"]["password"]}
    for name, client in seeded.items():
        if name == "user":
            continue
        for k, v in client.items():
            # Objects drop in as JSON; strings JSON-escaped, inside the template's quotes.
            values[f"{name}_{k}".upper()] = json.dumps(v) if isinstance(v, dict) else json.dumps(v)[1:-1]
    with open(os.path.join(HERE, config_file)) as f:
        rendered = string.Template(f.read()).substitute(values)
    return json.loads(rendered)


def run_plan(plan, browser):
    variant = json.dumps(plan.get("variant", {}))
    created = call("POST", f"{SUITE}/api/plan?" + urllib.parse.urlencode({"planName": plan["plan"], "variant": variant}),
                   plan["config"], expect=(201,))
    plan_id = created["id"]
    print(f"\n▶ {plan['label']}  ({SUITE}/plan-detail.html?plan={plan_id})")
    results = []
    for module in created["modules"]:
        name = module["testModule"]
        if plan.get("modules") and name not in plan["modules"]:
            continue  # a variant plan runs only the modules that exercise its variant
        params = {"test": name, "plan": plan_id}
        if module.get("variant"):
            params["variant"] = json.dumps(module["variant"])
        started = time.time()
        test_id = call("POST", f"{SUITE}/api/runner?" + urllib.parse.urlencode(params),
                       headers={"Content-Type": "application/json"}, expect=(201,))["id"]
        info = wait_finished(test_id, browser, looks_first=LOOKS_FIRST in name)
        logs = call("GET", f"{SUITE}/api/log/{test_id}")
        result = {
            "plan": plan["label"], "plan_name": plan["plan"], "module": name, "id": test_id,
            "status": info.get("status"), "result": info.get("result") or "UNKNOWN",
            "seconds": round(time.time() - started, 1),
            "failures": entries(logs, "FAILURE"), "warnings": entries(logs, "WARNING"),
        }
        results.append(result)
        print(f"  {result['result']:<8} {name}  ({result['seconds']}s)")
        for e in result["failures"]:
            print(f"           ✗ {e['src']}: {e['msg']}")
    try:
        os.makedirs(RESULTS, exist_ok=True)
        with urllib.request.urlopen(f"{SUITE}/api/plan/exporthtml/{plan_id}", timeout=120) as res:
            with open(os.path.join(RESULTS, f"{plan['label']}.zip"), "wb") as f:
                f.write(res.read())
    except Exception as e:  # noqa: BLE001 - the export is a convenience; results are already recorded
        print(f"  (HTML export of {plan_id} failed: {e})")
    return results


# The module that wants the user to look at the sign-in page and leave, then to
# come back with the same request_uri and sign in (PAR, RFC 9126 section 4).
LOOKS_FIRST = "reused-request-uri-prior-to-auth-completion"


def wait_finished(test_id, browser, looks_first=False):
    """Poll the module until it ends, playing the user's browser on the way.

    The suite's built-in browser (HtmlUnit) cannot run the hosted login, a
    Vite build loaded as <script type="module">, so no `browser` automation is
    configured: every URL the suite wants visited is left for "the user", and
    a real Chromium visits it here.
    """
    deadline = time.time() + MODULE_TIMEOUT
    context = browser.new_context()
    done, last_shot = set(), None
    try:
        while True:
            info = call("GET", f"{SUITE}/api/info/{test_id}")
            if info.get("status") in ("FINISHED", "INTERRUPTED"):
                return info
            running = call("GET", f"{SUITE}/api/runner/{test_id}", expect=(200, 404))
            b = (running.get("browser") if isinstance(running, dict) else None) or {}
            pending = [u for u in b.get("urlsWithMethod") or [] if (u["url"], u.get("method", "GET")) not in done]
            for u in pending:
                if looks_first:
                    last_shot = visit(context, u["url"], u.get("method", "GET"), signs_in=False)
                    looks_first = False
                else:
                    done.add((u["url"], u.get("method", "GET")))
                    last_shot = visit(context, u["url"], u.get("method", "GET")) or last_shot
                call("POST", f"{SUITE}/api/runner/browser/{test_id}/visit?" + urllib.parse.urlencode({"url": u["url"]}),
                     expect=(204, 404))
            if not pending and b.get("uploadsRequired") and last_shot is not None:
                upload_screenshot(test_id, last_shot)
                last_shot = None
            if time.time() > deadline:
                # 500 when the module finished meanwhile; the verdict below still holds.
                call("DELETE", f"{SUITE}/api/runner/{test_id}", expect=(200, 404, 500))
                info = call("GET", f"{SUITE}/api/info/{test_id}")
                info["result"] = "TIMEOUT"
                return info
            time.sleep(1)
    finally:
        context.close()


def visit(context, url, method, signs_in=True):
    """Act as the end user: sign in, approve consent or confirm sign-out until
    the OP hands the browser back to the suite. Returns a screenshot of what a
    module may ask the user to prove (the error page the OP kept the browser
    on, else the sign-in page it showed), or None. With signs_in=False the user
    only looks at the sign-in page."""
    page = context.new_page()
    print('VISIT', signs_in, url[-60:], flush=True)
    end_session_paths = ("/oauth/end_session", "/oauth/end-session", "/end-session")
    # A logout visit never signs in: with an id_token_hint the OP may end the
    # session without asking and rest on its sign-in page, which is the result.
    shot, signed_out = None, urllib.parse.urlsplit(url).path in end_session_paths
    if method == "POST":
        # Authorization request by form POST (OIDC Core 3.1.2.1), as the suite's log page does it.
        parts = urllib.parse.urlsplit(url)
        fields = "".join(f'<input type="hidden" name={quoteattr(k)} value={quoteattr(v)}>'
                         for k, v in urllib.parse.parse_qsl(parts.query, keep_blank_values=True))
        action = urllib.parse.urlunsplit(parts._replace(query=""))
        page.set_content(f'<form method="POST" action={quoteattr(action)}>{fields}</form>')
        page.eval_on_selector("form", "f => f.submit()")
    else:
        page.goto(url)
    def capture():
        nonlocal shot
        shot = page.screenshot(full_page=True)

    def mark_signed_out():
        nonlocal signed_out
        signed_out = True

    idle_since, deadline = None, time.time() + 60
    while time.time() < deadline:
        if page.url.startswith(SUITE + "/"):
            try:  # the suite's callback page posts what it received, then shows this marker
                page.wait_for_selector("#submission_complete", timeout=15000)
            except Exception:  # noqa: BLE001 - pages like post_logout_redirect have no marker
                page.wait_for_load_state("networkidle")
            page.close()
            return shot
        acted = False
        path = urllib.parse.urlsplit(page.url).path
        # After a sign-out the OP may show its sign-in page; that is the result
        # to capture, not a prompt to sign in again.
        on_login = path == "/login" and not signed_out and signs_in
        on_end_session = path in end_session_paths
        for selector, action in (
            ("input[name=email]", lambda: (capture(), page.fill("input[name=email]", END_USER["username"]),
                                           page.fill("#password", END_USER["password"]),
                                           page.click("form button[type=submit]"))),
            ("button:text-is('Allow')", lambda: page.click("button:text-is('Allow')")),
            ("button:text-is('Sign out')", lambda: (page.click("button:text-is('Sign out')"), mark_signed_out())),
        ):
            # The form can flash while the URL is still /oauth/authorize; signing in
            # there and again on /login would complete the request twice.
            if selector.startswith("input") and not on_login:
                continue
            if "Sign out" in selector and not on_end_session:
                continue  # the account pages carry a "Sign out" button too
            try:
                if page.locator(selector).first.is_visible() and page.locator(selector).first.is_enabled():
                    action()
                    acted = True
                    break
            except Exception:  # noqa: BLE001 - the page navigated mid-check; look again
                acted = True
                break
        if acted:
            idle_since = None
            page.wait_for_timeout(1000)
            continue
        idle_since = idle_since or time.time()
        if time.time() - idle_since > 6:
            break  # nothing to do and still on the OP: an error page
        page.wait_for_timeout(500)
    shot = page.screenshot(full_page=True)
    page.close()
    return shot


def upload_screenshot(test_id, png):
    """Fill the module's screenshot placeholders with what the OP showed; the
    module then ends as REVIEW, for a human to confirm it."""
    shot = "data:image/png;base64," + base64.b64encode(png).decode()
    images = call("GET", f"{SUITE}/api/log/{test_id}/images")
    for entry in images:
        if entry.get("upload") and not entry.get("img"):
            req = urllib.request.Request(f"{SUITE}/api/log/{test_id}/images/{entry['upload']}", data=shot.encode(),
                                         method="POST", headers={"Content-Type": "text/plain"})
            urllib.request.urlopen(req, timeout=60).read()


def entries(logs, level):
    return [{"src": e.get("src", "?"), "msg": e.get("msg", "")} for e in logs if e.get("result") == level]


# ── Verdict and JUnit ────────────────────────────────────────────────────────

def verdict(results, allowlist, expected=()):
    """Mark each module ok or not, and record which allow-list entries were used.

    A FAILED module that expected-failures.json lists is excused (its known OP
    gap is tracked in the ticket); any other outcome of a listed module counts
    as usual, so a harness break there still fails the run."""
    used = set()
    for r in results:
        problems = []
        if r["result"] not in ("PASSED", "WARNING", "REVIEW", "SKIPPED"):
            problems.append(f"{r['result']} (status {r['status']})")
        for w in r["warnings"]:
            hit = next((i for i, a in enumerate(allowlist)
                        if a["module"] in (r["module"], "*") and a["condition"] == w["src"]
                        and a.get("plan", r["plan"]) == r["plan"]), None)
            if hit is None:
                problems.append(f"WARNING not allow-listed: {w['src']}: {w['msg']}")
            else:
                used.add(hit)
        gaps = [e["gap"] for e in expected if e["plan"] == r["plan"] and r["module"] in e["modules"]]
        if gaps and r["result"] == "FAILED":
            r["expected_failure"] = ", ".join(gaps)
            problems = []
        elif gaps and not problems:
            r["unexpected_pass"] = ", ".join(gaps)
        r["problems"] = problems
    return used


def write_junit(results, path):
    by_plan = {}
    for r in results:
        by_plan.setdefault(r["plan"], []).append(r)
    out = ['<?xml version="1.0" encoding="UTF-8"?>', "<testsuites>"]
    for plan, rs in by_plan.items():
        fails = sum(1 for r in rs if r["problems"])
        skipped = sum(1 for r in rs if not r["problems"] and (r["result"] in ("SKIPPED", "REVIEW")
                                                              or r.get("expected_failure")))
        out.append(f'  <testsuite name={quoteattr(plan)} tests="{len(rs)}" failures="{fails}" skipped="{skipped}" '
                   f'time="{sum(r["seconds"] for r in rs):.1f}">')
        for r in rs:
            out.append(f'    <testcase classname={quoteattr(plan)} name={quoteattr(r["module"])} time="{r["seconds"]}">')
            if r["problems"]:
                body = "\n".join(r["problems"] + [f"{e['src']}: {e['msg']}" for e in r["failures"]])
                out.append(f'      <failure message={quoteattr(r["result"])}>{escape(body)}</failure>')
            elif r.get("expected_failure"):
                out.append(f"      <skipped message={quoteattr('expected failure: ' + r['expected_failure'])}/>")
            elif r["result"] in ("SKIPPED", "REVIEW"):
                why = "needs a human to review a screenshot" if r["result"] == "REVIEW" else "skipped by the suite"
                out.append(f"      <skipped message={quoteattr(r['result'] + ': ' + why)}/>")
            out.append(f'      <system-out>{escape(SUITE + "/log-detail.html?log=" + r["id"])}</system-out>')
            out.append("    </testcase>")
        out.append("  </testsuite>")
    out.append("</testsuites>")
    with open(path, "w") as f:
        f.write("\n".join(out) + "\n")


def main(argv):
    only = [argv[i + 1] for i, a in enumerate(argv) if a == "--plan" and i + 1 < len(argv)]
    wait_until("the OP's discovery document", lambda: call("GET", ISSUER + "/.well-known/openid-configuration"))
    wait_until("the conformance suite API", lambda: call("GET", SUITE + "/api/runner/available"))
    seeded = seed()

    with open(os.path.join(HERE, "plans.json")) as f:
        plans = json.load(f)
    with open(os.path.join(HERE, "warnings-allowlist.json")) as f:
        allowlist = json.load(f)
    for a in allowlist:
        if not a.get("justification", "").strip():
            raise SystemExit(f"warnings-allowlist.json: entry {a} has no justification")
    with open(os.path.join(HERE, "expected-failures.json")) as f:
        expected = json.load(f)
    for e in expected:
        if not all(str(e.get(k, "")).strip() for k in ("plan", "gap", "ticket", "reason")) or not e.get("modules"):
            raise SystemExit(f"expected-failures.json: entry {e.get('gap')} needs plan, gap, ticket, reason and modules")

    from playwright.sync_api import sync_playwright  # in the runner image only

    with open(os.path.join(RUN, "tls.spki")) as f:
        spki = f.read().strip()
    results = []
    with sync_playwright() as pw:
        # Chromium does not read SSL_CERT_FILE; pinning the job leaf's key is
        # the narrowest way to make it trust this stack and nothing else.
        browser = pw.chromium.launch(args=[f"--ignore-certificate-errors-spki-list={spki}"])
        for plan in plans:
            if only and plan["label"] not in only:
                continue
            plan["config"] = render_config(plan["config_file"], seeded)
            try:
                results.extend(run_plan(plan, browser))
            except APIError as e:  # the suite refused the plan: fail it, run the rest
                print(f"✗ {plan['label']}: {e}")
                results.append({"plan": plan["label"], "plan_name": plan["plan"], "module": "(plan)", "id": "",
                                "status": "ERROR", "result": "ERROR", "seconds": 0, "failures": [
                                    {"src": "conformance.py", "msg": str(e)}], "warnings": []})
        browser.close()

    used = verdict(results, allowlist, expected)
    os.makedirs(RESULTS, exist_ok=True)
    write_junit(results, os.path.join(RESULTS, "junit.xml"))
    with open(os.path.join(RESULTS, "summary.json"), "w") as f:
        json.dump(results, f, indent=2)

    bad = [r for r in results if r["problems"]]
    counts = {}
    for r in results:
        counts[r["result"]] = counts.get(r["result"], 0) + 1
    print("\n" + ", ".join(f"{v} {k}" for k, v in sorted(counts.items())) + f" across {len(results)} modules")
    xfail = [r for r in results if r.get("expected_failure")]
    if xfail:
        print(f"{len(xfail)} FAILED modules are expected failures (expected-failures.json): "
              + ", ".join(sorted({r["expected_failure"] for r in xfail})))
    for r in results:
        if r.get("unexpected_pass"):
            print(f"note: {r['plan']} / {r['module']} now ends {r['result']}; "
                  f"remove it from expected-failures.json ({r['unexpected_pass']})")
    if not only:
        for i, a in enumerate(allowlist):
            if i not in used:
                print(f"note: allow-list entry no longer needed: {a['module']} / {a['condition']}")
    for r in bad:
        print(f"✗ {r['plan']} / {r['module']}: " + "; ".join(r["problems"]))
    if not results:
        # Never a green run, and never a summary the regression check could read
        # as "every module passed": say why nothing ran.
        print("✗ no conformance module ran: the plans were not registered or none was selected "
              f"(--plan filter: {only or 'none'}); check the suite API and the stack logs")
    return 1 if bad or not results else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
