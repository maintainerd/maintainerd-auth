# MTN-021: Tenant rate-limit and audit settings returned by GET are refused when PUT back

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Likely (reported by the MTN-011 fixer while walking tenant mutation paths; not yet traced) |
| Mode | Both |
| Component | `internal/tenant` settings handlers and DTO validation (rate-limit and audit settings) |
| Standard | REST round-trip consistency |
| Found | Multi-tenancy work 2026-12-03 |

## Summary
Reading a tenant's rate-limit or audit settings with GET and sending the same body back with PUT is refused by validation. A console that loads the settings and saves them unchanged therefore fails.

## Acceptance criteria
- [ ] For each tenant settings resource, a test does GET and then PUT of the same body, and the PUT succeeds without changing the stored values.
- [ ] Validation and the response DTO agree on field names, types and defaults.

## Related
MTN-011, DAT-013 (atomic settings merge).

## Fix 2026-12-03
**Root cause (traced and reproduced on real Postgres):** `DefaultTenantSettingConfig` copied each empty list with `append([]string(nil), values...)`, which is a nil slice, so the defaults stored and returned `"exempt_ips": null` (rate-limit) and `"event_types": null` (audit); `validateStringList` / `validateAuditEventTypes` refuse null, so PUT of the GET body answered 400. Maintenance was fine. **Fix:** copy into `[]string{}`; the two list validators also accept null as an empty list, so rows already stored with null round-trip too. Response DTO and validation now agree (same keys, list types, defaults). REST and gRPC share the validators.

**Tests:** `TestTenantSettings_DefaultsRoundTripThroughValidation` (unit; failed with the nil-slice copy restored via `-overlay`), real Postgres `TestTenantSettings_GetPutRoundTrip` (GET → PUT → GET for rate-limit, audit, maintenance: 200 and unchanged; failed before the fix with "exempt_ips/event_types must be a list of strings").

**DB:** none required; existing null lists now validate.
