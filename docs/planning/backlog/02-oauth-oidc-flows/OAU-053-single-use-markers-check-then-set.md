# OAU-053: Single-use markers are check-then-set, so a parallel burst passes more than once

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (attack run on a test copy, 2026-12-31) |
| Mode | Both |
| Component | internal/platform/cache, internal/platform/dpop, internal/oauth, internal/authn |
| Standard | RFC 9449 §11 (DPoP replay), RFC 9700 §4.14 (refresh rotation), RFC 7523 §3 (assertion jti), CWE-294 |

## Problem

Single-use credentials were recorded as "seen then set": read the denylist,
and if unseen, write it. Two requests presenting the same value in the same
instant both read "unused" and both proceeded. On a test copy, one DPoP proof
replayed 20 times at once was accepted up to 3 times. The same read-then-write
backed back-channel logout tokens, client assertions and refresh-token rotation.

## Change

`cache.ClaimJTI` records and reports first-use in one step (Redis `SET NX`).
DPoP proof replay, back-channel logout tokens, client assertions and
refresh-token rotation now claim through it; a lost rotation race no longer
hands out a second token set. The DPoP replay memory now also covers the proof's
allowed clock skew, and RSA proof keys under 2048 bits are refused.

## Proof

`TestAttack_OAU_A11_ParallelProofReplay`, `TestDPoPNonce_ReplayAtTheTokenEndpoint`,
`ExchangeRefreshToken_LostRotationRaceIsInvalidGrant`.
