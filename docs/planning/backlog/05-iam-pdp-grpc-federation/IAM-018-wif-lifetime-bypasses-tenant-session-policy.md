# IAM-018: Workload-identity tokens use the client's raw TTL, bypassing the tenant's 1–60 minute access-lifetime policy and ignoring the subject token's expiry

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/federation/service_workload_exchange.go`, `internal/secpolicy/validation_setting.go`, `internal/platform/database/migration/019_create_clients_table.go` |
| Standard | RFC 8693 §2.2.1 (expires_in); NIST SP 800-63B §7 (session bounds); GCP/AWS STS practice of capping federated credentials |

## Summary
Every OAuth grant derives access-token lifetime from the tenant session policy. That policy is bounded to 1–60 minutes, and a client's `access_token_ttl` can only **shorten** it. The keyless workload exchange skips the policy entirely and uses `client.AccessTokenTTL` verbatim, which the DB only requires to be > 0. A five-minute CI OIDC token can therefore be traded for a token valid for days. A token minted that way outlives both the external credential and the tenant's own maximum. There is also no replay tracking of subject tokens (no `jti` cache), so one external token can be exchanged repeatedly until it expires.

## Evidence
`internal/federation/service_workload_exchange.go:236-249`
```go
ttlSeconds := defaultWorkloadTokenTTLSeconds
if client.AccessTokenTTL != nil && *client.AccessTokenTTL > 0 {
    ttlSeconds = *client.AccessTokenTTL
}
...
opts := &jwt.AccessTokenOptions{
    AccessTokenTTL: time.Duration(ttlSeconds) * time.Second,
```
OAuth path, for comparison. `internal/secpolicy/validation_setting.go:466-468`
```go
if client.AccessTokenTTL != nil && *client.AccessTokenTTL > 0 && *client.AccessTokenTTL < p.AccessTokenTTLSeconds {
    p.AccessTokenTTLSeconds = *client.AccessTokenTTL
}
```
The policy bound is set at `validation_setting.go:310` ("access_token_ttl_minutes must be between 1 and 60"). The DB constraint is only `access_token_ttl > 0` (`019_create_clients_table.go:128-129`). The subject token's `exp` is read by go-oidc for validity but never used to cap the result.

## Impact / failure scenario
A leaked workload token (for example from CI logs) stays usable long after the CI job and its OIDC token are gone. That defeats the main value of keyless federation, which is short-lived credentials. The tenant's configured maximum is silently exceeded.

## Root cause
The WIF path predates or duplicates the session-policy resolver instead of calling it.

## Recommended fix
- Compute `ttl = min(tenantSessionPolicy.AccessTokenTTL, client.AccessTokenTTL (if set), subject_exp - now, hard cap e.g. 1h)`.
- Optionally record subject-token `jti` (or a hash) for its lifetime to stop re-exchange.

## Acceptance criteria
- [ ] The WIF token lifetime never exceeds the tenant's access-token TTL or the subject token's remaining lifetime.
- [ ] The returned `expires_in` matches the token's `exp`.

## Tests to add
- `security_workload_exchange_test.go`: client TTL 86400, tenant policy 15 min → 900s. Subject exp in 120s → ≤120s.

## Related
IAM-004, IAM-017. Area 03 (session policy), area 02.

## Fix 2026-11-28
Commit 4d206a53. Workload-token lifetime = the tenant session policy's access-token TTL (`secpolicy.ResolveEffectiveSessionPolicy`; the client TTL may only shorten it), capped at 3600 s and at the subject token's remaining lifetime. An already expired subject token → `invalid_grant`. `expires_in` uses the same value. New consumer interface `federation.AccessTokenLifetime`, wired by `federation.SetAccessTokenLifetime` in `internal/app/services.go` (adapter `federationAccessTokenLifetime`). The mint function was not touched.
- Test: `TestWorkloadTokenTTL` (4 subtests). It fails with the old client-TTL-verbatim logic (overlay).
- Not done: a subject-token `jti` replay cache (optional in the ticket).
