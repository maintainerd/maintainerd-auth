# OAU-037: `acr_values` is matched by exact string, so a stronger session fails a weaker request

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_authorize.go` (`enforceRequestedAuthContext`) |
| Standard | OIDC Core §3.1.2.1 (`acr_values`), §5.5.1.1 |
| Found | Re-audit 2026-11-28 |

## Summary
The authorize endpoint satisfies `acr_values` only when one requested value equals the session's `acr` exactly. This server issues ordered levels (`1` = single factor, `2` = MFA; `jwt.ACRLevel1/2`, advertised in discovery). An RP asking for `acr_values=1` therefore gets `step_up_required` for a user whose session is already at `2`.

## Evidence
`internal/oauth/service_authorize.go:419-435`:
```go
for _, requested := range strings.Fields(req.ACRValues) {
    if requested == claims.ACR {
        satisfied = true
```
Discovery advertises both levels: `internal/oauth/handler_discovery.go:62`.

## Impact / failure scenario
An RP that sends `acr_values=1` (meaning "at least a login") cannot sign in any user who completed MFA; the hosted UI keeps reporting step-up required. OIDC also treats `acr_values` as a voluntary request, so a hard failure is already stricter than the spec.

## Root cause
ACR values are compared as opaque strings although the server defines them as an ordered scale.

## Recommended fix
Treat known levels as ordered: the session satisfies the request when its level is ≥ the lowest requested known level; keep exact match for unknown values. Keeps: fail-closed when claims are missing, `step_up_required` code for genuinely weaker sessions, and the tenant `RequiredACR` branch.

## Acceptance criteria
- [ ] Session acr=2, `acr_values=1` → code issued.
- [ ] Session acr=1, `acr_values=2` → `step_up_required` (unchanged).

## Tests to add
- Table test for `enforceRequestedAuthContext` over (session acr × requested values).

## Related
OAU-006 (broker path skips acr checks), OAU-018 (PAR drops acr_values).

## Fix 2026-11-28
- `acrSatisfies`: the known levels 1 < 2 are ordered; unknown values still need an exact match.
- Test: `TestAuthorize_ACRValuesAreOrdered` (failed against the old service via overlay).
