#!/usr/bin/env python3
"""Curated security-guard mutation check (TST-020 case 2).

Each mutant disables one authentication, token or tenant guard by rewriting
one exact snippet in a copy of its file, then runs the owning package's tests
against that copy with `go test -overlay` (the working tree is never edited).
A mutant is KILLED when the tests fail. The run fails if any mutant SURVIVES,
or if a snippet no longer exists (the guard moved: update the table).

    python3 scripts/mutation_guards.py            # all mutants
    python3 scripts/mutation_guards.py M08 M12    # some
    python3 scripts/mutation_guards.py --check    # only that each snippet still exists (CI, every push)

Add a row whenever a guard gets its first killing test.
"""
import json
import os
import subprocess
import sys
import tempfile

# id, package, file, original snippet, mutated snippet, guard
MUTANTS = [
    ("M08", "./internal/oauth", "internal/oauth/service_token.go",
     'if authCode.CodeChallenge == "" && req.CodeVerifier != "" {',
     'if false && authCode.CodeChallenge == "" && req.CodeVerifier != "" {',
     "PKCE downgrade: a verifier for a challenge-less code"),
    ("M12", "./internal/oauth", "internal/oauth/service_token.go",
     "if _, err := s.refreshTokenRepo.RevokeByFamily(ctx, token.FamilyID); err != nil {",
     "if err := error(nil); err != nil {",
     "refresh reuse revokes the family"),
    ("M-ps", "./internal/platform/jwt", "internal/platform/jwt/jwt.go",
     "if method != jwtlib.SigningMethodPS256 {",
     "if method == nil {",
     "only PS256 among RSA-PSS"),
    ("M-iss", "./internal/platform/jwt", "internal/platform/jwt/token_type.go",
     "if !IsSelfIssued(iss) {",
     "if false && !IsSelfIssued(iss) {",
     "issuer allow-list"),
    ("M13", "./internal/platform/middleware", "internal/platform/middleware/jwt_middleware.go",
     "if !StepUpIsFresh(claims, StepUpTTLSeconds(r), clock.Now(clk)) {",
     "if false && !StepUpIsFresh(claims, StepUpTTLSeconds(r), clock.Now(clk)) {",
     "step-up freshness"),
    ("M-csrf", "./internal/platform/middleware", "internal/platform/middleware/csrf.go",
     'if headerToken == "" || headerToken != cookie.Value {',
     'if headerToken == "" && false {',
     "CSRF double-submit comparison"),
    ("M30", "./internal/platform/middleware", "internal/platform/middleware/first_party_middleware.go",
     "audience != clientID ||",
     "(audience != clientID && false) ||",
     "first-party gate: aud must be the client"),
    ("M14", "./internal/server", "internal/server/router.go",
     "cookieAuth.Use(securityMiddleware.RequireFirstPartyClient(application.ClientService))",
     "_ = application.ClientService",
     "first-party gate mounted on the account surface"),
    ("M-dpop", "./internal/platform/dpop", "internal/platform/dpop/dpop.go",
     "if !first {",
     "if !first && false {",
     "DPoP proof jti replay"),
    ("M15", "./internal/authn", "internal/authn/service_reset_password.go",
     "if user.TenantID != clientTenantID(client) {",
     "if false && user.TenantID != clientTenantID(client) {",
     "reset link bound to the client's tenant"),
    ("M16", "./internal/idp", "internal/idp/service_federation_broker.go",
     'if hasNonce && strings.TrimSpace(tokNonce) != "" && tokNonce != nonce {',
     'if false && hasNonce && strings.TrimSpace(tokNonce) != "" && tokNonce != nonce {',
     "upstream OIDC nonce"),
    ("M40", "./internal/federation", "internal/federation/service_workload_exchange.go",
     "if client.TenantID != fed.TenantID {",
     "if false && client.TenantID != fed.TenantID {",
     "workload client in the federation's tenant"),
]


def read(path):
    with open(path) as f:
        return f.read()


def run(mutant, workdir):
    mid, pkg, path, old, new, guard = mutant
    src = read(path)
    if old not in src:
        return "STALE", f"snippet not found in {path}"
    mutated = os.path.join(workdir, mid + "_" + os.path.basename(path))
    with open(mutated, "w") as f:
        f.write(src.replace(old, new, 1))
    overlay = os.path.join(workdir, mid + ".json")
    with open(overlay, "w") as f:
        json.dump({"Replace": {os.path.abspath(path): mutated}}, f)
    proc = subprocess.run(
        ["go", "test", "-overlay", overlay, "-p", "1", "-count=1", pkg],
        capture_output=True, text=True)
    out = proc.stdout + proc.stderr
    if "[build failed]" in out or "setup failed" in out:
        return "BROKEN", out[-400:]
    return ("KILLED" if proc.returncode != 0 else "SURVIVED"), guard


def main():
    if sys.argv[1:] == ["--check"]:
        stale = [m for m in MUTANTS if m[3] not in read(m[2])]
        for m in stale:
            print(f"{m[0]} STALE: snippet not found in {m[2]}; update it to the guard's current code ({m[5]})")
        sys.exit(1 if stale else 0)
    want = set(sys.argv[1:])
    failed = False
    with tempfile.TemporaryDirectory() as workdir:
        for m in MUTANTS:
            if want and m[0] not in want:
                continue
            verdict, note = run(m, workdir)
            print(f"{m[0]:8} {verdict:9} {m[2]}  ({note})", flush=True)
            if verdict != "KILLED":
                failed = True
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
