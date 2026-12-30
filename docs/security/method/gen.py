import json,collections,sys,os,datetime
import catalogue as cat
A=json.load(open('A.json')); rep=json.load(open('rep.json'))
cc=json.load(open('classcounts.json'))
classfeat=cc['class_feature']; perclass=cc['per_class']
# group classes by feature, preserving catalogue order
byfeat=collections.OrderedDict((f,[]) for f,_,_ in cat.FEATURES)
for cid,(sc,ctrl,v,code,tests) in cat.C.items():
    byfeat[classfeat[cid]].append(cid)
VE={"protected":"Protected","fixed":"Fixed in this audit","n/a":"Does not apply"}
OUT="docs/security"; os.makedirs(OUT+"/features",exist_ok=True)
today=datetime.date(2026,12,31).isoformat()
total_core=1398; total_rel=len(A)

def feat_page(fid,name,blurb):
    L=[f"# {name} — security self-audit\n",
       f"_{blurb}_\n",
       "This page lists the attack classes drawn from the CVEs of comparable identity servers and login libraries, our control for each, and the test that proves it. See the [overview](../README.md) for how the list was built and what \"self-audit\" means here.\n"]
    fixed=[c for c in byfeat[fid] if cat.C[c][2]=="fixed"]
    if fixed:
        L.append(f"**Fixed in this audit:** {', '.join(fixed)}.\n")
    for cid in byfeat[fid]:
        sc,ctrl,v,code,tests=cat.C[cid]
        n=perclass.get(cid,0); reps=rep.get(cid,[])
        L.append(f"## {cid} — {VE[v]}")
        L.append(f"*Seen in ~{n} CVEs of comparable products.* Examples: {', '.join(reps[:5])}.\n")
        L.append(f"**Attack.** {sc}\n")
        L.append(f"**Our control.** {ctrl}\n")
        L.append(f"**Where.** `{code}`\n")
        L.append(f"**Proof.** {', '.join('`'+t+'`' for t in tests)}\n")
    open(f"{OUT}/features/{fid}.md","w").write("\n".join(L)+"\n")

for fid,name,blurb in cat.FEATURES: feat_page(fid,name,blurb)

# overview
fixed_all=[(cid,cat.C[cid]) for f in byfeat for cid in byfeat[f] if cat.C[cid][2]=="fixed"]
ov=[f"# maintainerd-auth security self-audit\n",
 f"_Last updated {today}. Covers release v0.2.3 and the current `main`._\n",
 "## What this is\n",
 "We cannot afford an independent audit, so this is a **self-audit**: we attacked our own build and measured it against published standards. It is written to be checkable — every claim links to the code and to a test you can run. It makes no claim of being complete or independently certified, and it never says \"no vulnerabilities\". It says, for each known class of attack against products like ours, what we do about it and how you can verify it.\n",
 "We do not call this \"CVE compliant\": a CVE is a single reported flaw in a single product, not a standard to comply with. What we did instead is collect the CVEs of comparable identity servers and login libraries, group them into attack classes, and make sure each class is either prevented, fixed, or does not apply to what we ship — with a test as evidence.\n",
 "## How the list was built\n",
 f"We cloned the public CVE list (CVEProject/cvelistV5) and selected every published CVE that names an identity product, a login library, or one of our protocols (OAuth, OIDC, SAML, JWT, WebAuthn, DPoP). That left **{total_rel:,}** CVEs of peer products and libraries (a further set of same-named but unrelated products, {total_core:,} after removing look-alikes, was read to check no class was missing). We grouped them into ~40 attack classes with a reproducible script. The method, and the script, are in [cve-method.md](cve-method.md). Counts overlap because one CVE can belong to several classes.\n",
 "## Scope\n",
 "Only the features this release actually ships. Future features (SCIM, and others) will be audited when they ship, each with its own report. Features we do **not** ship are listed as not-applicable at the end of this page, with the reason.\n",
 "## Status at a glance\n",
 "| Feature | Attack classes | Fixed in this audit |",
 "|---|---|---|"]
for fid,name,blurb in cat.FEATURES:
    cids=byfeat[fid]; fx=[c for c in cids if cat.C[c][2]=="fixed"]
    ov.append(f"| [{name}](features/{fid}.md) | {len(cids)} | {', '.join(fx) if fx else '—'} |")
ov+=["",
 "## What this audit fixed\n",
 "Each of these was a working attack on a test copy of the shipped code, now closed and kept closed by a test. None was ever run against the live demo.\n"]
labels={"OAU-CLIENTAUTH":"A no-secret (public) client could start a CIBA backchannel request and make the server email users / learn who exists.",
 "OAU-REFRESH":"A rotated refresh token used many times at once could fork a second session.",
 "OAU-DEVICE":"CIBA accepted a client that could not authenticate; approval mails to one user were uncapped.",
 "OAU-DPOP":"A single DPoP proof replayed many times at once was accepted more than once; RSA proof keys had no minimum size; the replay memory was shorter than the proof's allowed clock skew.",
 "JWT-ALG":"A JOSE \"crit\" header was ignored on our own tokens, client assertions and DPoP proofs.",
 "FED-LINK":"An upstream sign-in token kept single-use by hashing its text could be re-spelled and exchanged again.",
 "MFA-BRUTE":"One-time and backup codes could be guessed in parallel faster than the limit.",
 "PWD-BRUTE":"Passwords could be guessed in parallel faster than the lockout (the CVE-2024-4629 class).",
 "PWD-RESET":"A reset or sign-in link left in an old mailbox still worked after an email or password change."}
seen=set()
for cid,(sc,ctrl,v,code,tests) in fixed_all:
    if cid in seen: continue
    seen.add(cid)
    ov.append(f"- **{cid}** — {labels.get(cid,sc)}  \n  Proof: {', '.join('`'+t+'`' for t in tests if t.startswith('Test') or 'Attack' in t)[:400] or '`'+tests[0]+'`'}")
ov+=["","## Features we do not ship (not applicable)\n","| Not shipped | Why |","|---|---|"]
for n,why in cat.NOT_SHIPPED: ov.append(f"| {n} | {why} |")
ov+=["","## Standards","See [standards.md](standards.md) for how we map to OWASP ASVS 5.0, the OWASP API Security Top 10, OWASP Top 10, RFC 9700 (OAuth 2.0 BCP), RFC 8725 (JWT BCP), NIST SP 800-63B and the CWE Top 25.\n",
 "## Running the proof","```\n# unit and service tests\ngo test ./internal/...\n# the attack suite against real Postgres and Redis\ngo test -tags integration ./tests/integration\n```\nThe attack tests are the files named `tests/integration/attack_*_test.go`.\n"]
open(f"{OUT}/README.md","w").write("\n".join(ov)+"\n")
print("wrote",len(cat.FEATURES),"feature pages + README")
