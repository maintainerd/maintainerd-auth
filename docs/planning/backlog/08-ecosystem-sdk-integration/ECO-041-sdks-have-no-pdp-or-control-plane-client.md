# ECO-041: Neither SDK wraps the PDP, the policy bundle or any control-plane RPC, so core and every platform service hand-roll them

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Missing feature |
| Severity | Medium |
| Confidence | Confirmed (read both SDKs at maintainerd-sdk 9a9feb4 and maintainerd-sdk-javascript 660252c) |
| Mode | Both |
| Component | maintainerd-sdk `sdk.go`, `authz/`; maintainerd-sdk-javascript `src/index.ts` |
| Standard | — |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
The SDKs mint service tokens, verify access tokens, discover endpoints and introspect. They have nothing for the calls a platform service makes to auth at runtime: `Authorize` (the PDP), `GetMyPolicyBundle` (local evaluation) and the provisioning RPCs core makes. Each consumer must generate stubs (ECO-040), build per-RPC credentials with transport security, and write its own bundle cache and invalidation.

## Evidence
- Go `sdk.Config` dials only `SecretAddr`; `Auth` is a token verifier, not a client (maintainerd-sdk `sdk.go:36-65`).
- `authz/` evaluates grants carried in the token. No call to `/api/v1/authorize` or `GetMyPolicyBundle` exists (`grep -rn "policy-bundle\|PolicyBundle\|/authorize"` finds none).
- JS `src/index.ts` exports credentials, discovery, verify, introspect, apiClient and profile only.

## Impact / failure scenario
Every platform service writes the same PDP client, retry policy and cache, and each gets fail-open or cache-staleness wrong in its own way (the pattern ECO-031 records in core).

## Root cause
The SDKs were built for relying parties and resource servers, not for platform services that call the PDP.

## Recommended fix
- Go: `sdk.Config.AuthAddr`, giving `Client.Authz` with `Authorize(ctx, action, resource)` (fails closed on `Unavailable`), and `authz.BundleSource`, which fetches `GetMyPolicyBundle` with `if_none_match` and refreshes on a timer. Built on the stubs from ECO-040.
- JS: `authorize()` and `policyBundle()` over the REST twin (`POST /api/v1/authorize`, `GET /api/v1/services/me/policy-bundle` with ETag).
- Update `docs/integration/core.md` §11.

## Acceptance criteria
- [ ] A service can ask the PDP in one call from each SDK, against a live auth (the ECO-027 contract stack).
- [ ] An `Unavailable` decision is a deny in both SDKs.

## Tests to add
- Contract tests in both SDK repos against the seeded auth (ECO-027).

## Related
ECO-040, ECO-027, ECO-031, IAM-031. Contract: `docs/integration/core.md` §6, §11.

## Follow-up 2026-12-19

The SDK clients do not yet wrap `TenantService/SetTenantBillingStatus` (IAM-033) or `InviteTenantOwner` (ECO-038). They are also pinned to an auth `main` commit until auth tags `api/vX.Y.Z`.
