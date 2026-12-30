# OAU-055: A JOSE "crit" header is ignored on our tokens, client assertions and DPoP proofs

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (code read + test, 2026-12-31) |
| Mode | Both |
| Component | internal/platform/jwt (critical.go), internal/platform/dpop, internal/oauth/authentication.go |
| Standard | RFC 7515 §4.1.11 (the "crit" header), RFC 8725 |

## Problem

The JWT library does not inspect the `crit` header, and nothing in our code did
either. A token that lists a critical extension the receiver must understand was
read as if the extension were absent, against RFC 7515 §4.1.11. This covered our
own access/ID tokens, client assertions and DPoP proofs.

## Change

`jwt.RefuseCritical` rejects any token carrying a `crit` header; every parser of
a token or proof calls it before the key lookup.

## Proof

Covered by the token-validation tests and the federation forged-token test
(`ValidateOIDCToken_Refusals`, `criticalHeaderToken`).
