# IDP-027: SAML single-use guards (RelayState nonce, IdP LogoutRequest ID, exchange code) are check-then-set, so concurrent replays both succeed

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_saml_slo.go` (`markSAMLMessageSeen`), `internal/idp/service_saml.go` (`enforceRelayStateSingleUse`, `ExchangeSAMLCode`), `internal/platform/cache/cache.go` |
| Standard | SAML 2.0 Profiles §4.1.4.5 (one-time use of bearer assertions); RFC 6749 §4.1.2 (code single use) |

## Summary
Replay protection for SAML is implemented as `GET key` → if absent `SET key`. Two requests carrying the same RelayState (and therefore the same SAMLResponse) that arrive concurrently both observe "absent" and both proceed, each minting a session and a credential set. The same pattern applies to IdP-initiated LogoutRequest IDs, and `ExchangeSAMLCode` does `GET` then `DEL`, so one exchange code can be redeemed twice by racing requests. The store interface offers no atomic primitive.

## Evidence
`internal/idp/service_saml_slo.go:347-359`
```go
var seen bool
if err := s.samlStore.GetSession(ctx, key, &seen); err == nil {
	return true, nil
}
if err := s.samlStore.SetSession(ctx, key, true, samlRelayNonceTTL); err != nil { ... }
return false, nil
```
`internal/idp/service_saml.go:299-304` — `GetSession(...)` then `_ = s.samlStore.DeleteSession(ctx, key)`.
`internal/platform/cache/cache.go:295-316, 320-324` — `SetSession` is a plain `SET`; the `WebAuthnSessionStore` interface has only Set/Get/Delete.
Note also that the RelayState nonce is burned (`service_saml.go:121`) before the Response is validated, so anyone who sees a RelayState (it travels in the IdP redirect URL) can cancel that login — minor.

## Impact / failure scenario
An attacker who captures a SAMLResponse+RelayState (or an exchange code) and races the legitimate POST obtains a parallel session/credential set; the "single-use" guarantees documented in `docs/features/federation.md` do not hold under concurrency.

## Root cause
Non-atomic check-then-set over a generic session store.

## Recommended fix
Add `SetNX(ctx, key, value, ttl) (bool, error)` and `GetDel(ctx, key, dest) error` to the store (Redis `SET NX PX` / `GETDEL`) and use them in `markSAMLMessageSeen` and `ExchangeSAMLCode`. Mark the RelayState nonce only after the Response signature validates (or key the replay cache on the assertion ID as well).

## Acceptance criteria
- [ ] N concurrent ACS posts with the same RelayState yield exactly one success.
- [ ] N concurrent exchanges of one code yield exactly one credential set.

## Tests to add
- Cache test for `SetNX`/`GetDel` (miniredis).
- Concurrency test (goroutines) for `enforceRelayStateSingleUse` and `ExchangeSAMLCode` with a fake atomic store.

## Related
- IDP-017 (SAML exchange code is an unbound bearer), IDP-018.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `e5fedadc`).** `cache.Cache` gains `SetSessionNX` (Redis `SET NX`) and `GetDelSession` (`GETDEL`). The federation service's store is a new consumer interface `idp.SAMLSessionStore` (set, set-NX, get-del). `markSAMLMessageSeen` (RelayState nonces and IdP LogoutRequest IDs) uses `SET NX`; `ExchangeSAMLCode` uses `GETDEL`. The RelayState is burned only after the Response validates, so a stranger who saw it cannot cancel the login.
**Tests:** `TestSetSessionNXAndGetDelSession` (miniredis), `TestEnforceRelayStateSingleUse_Concurrent` (20 goroutines, one wins), `TestFederationService_ExchangeSAMLCode/concurrent_redemptions_yield_exactly_one_credential_set`. Needs Redis ≥ 6.2 for `GETDEL`.
