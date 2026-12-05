# AUN-014: A trusted-device row is keyed by (user, device) without the tenant, so trusting a browser in one tenant silently drops the trust granted in another

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/mfa/service_mfa.go`, `internal/platform/database/migration/046_create_user_trusted_devices_table.go` |
| Standard | OWASP ASVS v4 V2.2.5 (remember-device must not weaken or confuse MFA state) |

## Summary
`IssueTrustedDevice` upserts on the partial unique index `(user_id, device_fingerprint) WHERE deleted_at IS NULL` and, on conflict, overwrites `tenant_id`, the secret hash and the expiry of the existing row. `TrustedDeviceValid` then matches on `(user_id, tenant_id, hash)`. A user who holds identities in two tenants and ticks "remember this browser" in the second tenant therefore has the first tenant's trust row rewritten — the first tenant's trust silently disappears, and the secret the browser is holding for it is replaced.

## Evidence

Conflict target is tenant-free, and the update rewrites `tenant_id` — `internal/mfa/service_mfa.go:1831`
```go
	err = s.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:     []clause.Column{{Name: "user_id"}, {Name: "device_fingerprint"}},
			TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "deleted_at IS NULL"}}},
			DoUpdates: clause.Assignments(map[string]any{
				"tenant_id":         rec.TenantID,
				"device_token_hash": rec.DeviceTokenHash,
				...
```

The fingerprint itself carries no tenant — `internal/mfa/service_mfa.go:1887`
```go
func deviceFingerprint(userID int64, deviceID, userAgent string) string {
	seed := strings.TrimSpace(deviceID)
	if seed == "" { seed = strings.TrimSpace(userAgent) }
	return crypto.HashAuthorizationCode(fmt.Sprintf("%d|%s", userID, seed))
}
```

…but validation is tenant-scoped, deliberately and correctly — `internal/mfa/service_mfa.go:1769`
```go
	err := s.db.WithContext(ctx).
		Where("user_id = ? AND tenant_id = ? AND device_token_hash = ? AND deleted_at IS NULL AND trusted_until > ?",
			userID, tenantID, hash, now).
```
with the comment above it explaining that the tenant predicate is load-bearing ("A user who ticked 'trust this browser' in a lax tenant therefore skipped MFA in a strict `mode: enforced` tenant on the same account").

Browser-side, there is one `__Host-mfa_trusted_device` cookie per host and one `__Host-device_id` (`internal/platform/cookie/cookie.go:261`,`:298`), so the browser also has no per-tenant slot to hold two secrets — the second grant overwrites the first there too.

Note the precondition: a single `users` row is tenant-scoped (`users.tenant_id`), so one user id normally belongs to one tenant. The multi-tenant case arises from the cross-tenant identity provisioning described in AUN-001, and from any future support for one user across tenants. Today this is therefore mostly a latent defect — unless AUN-001 is exploited, in which case it also becomes a way to quietly strip a victim's device trust.

## Impact / failure scenario
Device trust is silently revoked in tenant A when the same user trusts the same browser in tenant B: the user is re-challenged for MFA where they expected not to be, and `user_trusted_devices` no longer reflects the grants that were actually made (an audit-trail gap, since the row's tenant is rewritten in place rather than a second row being created). The correct behaviour — one trust grant per (user, tenant, device) — is what the validator already assumes.

## Root cause
The uniqueness key was chosen to dedupe per device and per user, before the tenant predicate was added to the validator; the two were never reconciled.

## Recommended fix
- Add `tenant_id` to the partial unique index and to the `OnConflict` target, so trust is one row per `(user_id, tenant_id, device_fingerprint)`; drop `tenant_id` from the `DoUpdates` assignment list.
- Include the tenant in `deviceFingerprint`'s seed, or keep the fingerprint tenant-free and rely solely on the composite key — either is fine as long as the index and the validator agree.
- Edit the canonical create migration in place per `docs/contributing/database-migrations.md`.

## Acceptance criteria
- [ ] Trusting the same browser in two tenants produces two rows, and both remain valid in their own tenant.
- [ ] `TrustedDeviceValid` is unchanged in behaviour for the single-tenant case.
- [ ] Re-trusting the same browser in the same tenant still rotates the secret in place (no duplicate rows).

## Tests to add
- `internal/mfa/service_trusted_device_test.go`: issue for (user, tenant A) then (user, tenant B); both validate in their own tenant and neither validates in the other.
- `internal/mfa/service_trusted_device_test.go`: re-issue in the same tenant rotates the hash and keeps one row.

## Related
- AUN-001 — the cross-tenant identity provisioning that makes the multi-tenant user real today.

## Fix 2026-11-28
Commit a8a79ee3. `uq_user_trusted_devices_user_fingerprint` is now `(user_id, tenant_id, device_fingerprint)` (edited in `046_create_user_trusted_devices_table.go`). `IssueTrustedDevice`'s ON CONFLICT targets the same three columns and no longer updates `tenant_id`. Trusting a browser in one tenant therefore no longer overwrites another tenant's trust row. `TrustedDeviceValid` already filtered on tenant.
- Test: `TestMFAService_IssueTrustedDevice/upserts_one_row_and_returns_a_non-empty_secret` asserts the three-column conflict target. It fails without the fix.
- DB: `DROP INDEX uq_user_trusted_devices_user_fingerprint; CREATE UNIQUE INDEX uq_user_trusted_devices_user_fingerprint ON user_trusted_devices (user_id, tenant_id, device_fingerprint) WHERE deleted_at IS NULL;`
