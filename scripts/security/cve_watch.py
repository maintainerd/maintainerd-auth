#!/usr/bin/env python3
"""Flag newly published CVEs of identity products/libraries that do not fall
into a known attack class from the security self-audit.

It clones (shallow) the public CVE list, selects the CVEs that name an identity
product, a login library, or one of our protocols, and classifies them with the
same regexes the audit used (docs/security/method/cls.py). A selected CVE that
is newer than --since and matches no class is printed as a possible new attack
class to answer; the process exits non-zero so CI fails and a maintainer looks.

This is deliberately about *coverage of attack classes*, not "are we affected" —
govulncheck already fails the build for a vulnerable dependency we call.
"""
import argparse
import datetime
import importlib.util
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile

PROTO = re.compile(
    r"\b(oauth|oidc|openid|saml|jwt|jose|json web token|webauthn|fido2?|passkey|"
    r"dpop|scim|mfa|totp|single sign-?on|\bsso\b|identity provider|\bidp\b)\b",
    re.I,
)
VENDOR = re.compile(
    r"\b(keycloak|authentik|zitadel|\bory\b|hydra|kratos|gluu|authelia|dex|casdoor|"
    r"logto|supertokens|fusionauth|wso2|openam|shibboleth|simplesamlphp|node-saml|"
    r"python-social-auth|passport|oauthlib|doorkeeper|panva|jose|golang-jwt|go-oidc|"
    r"pyjwt|crewjam)\b",
    re.I,
)


def load_classes():
    here = pathlib.Path(__file__).resolve().parents[2] / "docs/security/method/cls.py"
    src = here.read_text()
    spec = importlib.util.spec_from_loader("cls", loader=None)
    mod = importlib.util.module_from_spec(spec)
    exec(compile(src, str(here), "exec"), mod.__dict__)  # noqa: S102 - trusted repo file
    return mod.K  # list of (id, feature, compiled regex)


def iter_cves(root):
    for dirpath, _, files in os.walk(root):
        for fn in files:
            if fn.startswith("CVE-") and fn.endswith(".json"):
                yield os.path.join(dirpath, fn)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument(
        "--since",
        default=(datetime.date.today() - datetime.timedelta(days=8)).isoformat(),
    )
    ap.add_argument("--clone", default=os.environ.get("CVE_REPO", ""))
    args = ap.parse_args()

    root = args.clone
    if not root:
        tmp = tempfile.mkdtemp()
        subprocess.run(
            ["git", "clone", "--depth", "1",
             "https://github.com/CVEProject/cvelistV5", tmp],
            check=True,
        )
        root = os.path.join(tmp, "cves")

    classes = load_classes()
    since = args.since
    unclassified = []
    scanned = 0
    for path in iter_cves(root):
        try:
            d = json.load(open(path))
        except Exception:
            continue
        meta = d.get("cveMetadata", {})
        if meta.get("state") != "PUBLISHED":
            continue
        if (meta.get("datePublished") or "")[:10] < since:
            continue
        cna = d.get("containers", {}).get("cna", {})
        text = " ".join(x.get("value", "") for x in cna.get("descriptions", []))
        affected = " ".join(
            (a.get("vendor", "") + " " + a.get("product", ""))
            for a in cna.get("affected", [])
        )
        blob = text + " " + affected
        if not (VENDOR.search(blob) or PROTO.search(blob)):
            continue
        scanned += 1
        if not any(r.search(blob) for _, _, r in classes):
            unclassified.append((meta.get("cveId"), (meta.get("datePublished") or "")[:10], text[:160]))

    print(f"scanned {scanned} relevant CVEs published since {since}")
    if unclassified:
        print(f"\n{len(unclassified)} do not match a known attack class — review for a new class:")
        for cid, pub, t in sorted(unclassified):
            print(f"  {cid} ({pub}) {t}")
        sys.exit(1)
    print("all relevant new CVEs fall into known attack classes.")


if __name__ == "__main__":
    main()
