# IDP-113: Upstream token single-use is keyed on the token text, so a re-encoding replays

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (unit test, 2026-12-31) |
| Mode | Both |
| Component | internal/idp (service_federation_exchange.go) |
| Standard | RFC 8693 (token exchange), CWE-294 |

## Problem

`POST /federation/token` made an upstream ID token single-use by storing a hash
of the raw token string. One signed JWT has many byte spellings that all verify
(a trailing newline, the unused low bits of a base64 segment), so a re-encoded
copy hashed differently and was accepted as a fresh token — session after
session from one captured upstream token.

## Change

The single-use marker is now keyed on the token's verified claims (canonical
JSON), not its text, so every spelling of the same token collapses to one key.

## Proof

`FederationService_ExchangeExternalToken_OptInAndReplay` (the "re-encoded" subtest).
