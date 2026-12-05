# AUN-004: The SMS login daily send budget is looked up for tenant 0, so it resolves to "no limit" on every deployment

> 🔁 **Duplicate of [PLT-003](../07-platform-infra/PLT-003-sms-send-cost-controls-are-inert.md)** (lead review 2026-10-15). Fix and track on PLT-003; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [PLT-003](../07-platform-infra/PLT-003-sms-send-cost-controls-are-inert.md) |
| Type | Bug · Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_sms_login.go`, `internal/platform/security/security.go` |
| Standard | OWASP ASVS v4 V2.2.1; OWASP "SMS pumping" / toll-fraud guidance |

## Summary
`SendOTP` calls the daily SMS budget guard with a hardcoded tenant id of `0`. `smsDailySendLimitFromDB` queries `sms_config` for that tenant, finds no row, and returns `0`; `CheckAndRecordSMSDailyBudget` treats `limit <= 0` as "unlimited" and returns immediately. The per-tenant `daily_send_limit` column exists, defaults to 1000, and is never consulted. The only cost control on an unauthenticated, attacker-driven SMS send is therefore absent.

## Evidence

`internal/authn/service_sms_login.go:141`
```go
	if err := security.CheckAndRecordSMSDailyBudget(ctx, "global", smsDailySendLimit(s.db, 0)); err != nil {
```

`internal/authn/service_sms_login.go:346`
```go
func smsDailySendLimitFromDB(db *gorm.DB, tenantID int64) int {
	if db == nil { return 1000 }
	var limit int
	if err := db.Table("sms_config").
		Select("daily_send_limit").
		Where("tenant_id = ? AND status = 'active' AND deleted_at IS NULL", tenantID).
		Scan(&limit).Error; err != nil || limit == 0 {
		return 0
	}
	return limit
}
```

`internal/platform/security/security.go:648`
```go
func CheckAndRecordSMSDailyBudget(ctx context.Context, scope string, limit int) error {
	if limit <= 0 {
		return nil
	}
```

`sms_config` is tenant-scoped and has no tenant 0 — `internal/platform/database/migration/005_create_sms_config_table.go:15,22` declare `tenant_id BIGINT NOT NULL` with an FK to `tenants` and `daily_send_limit INTEGER NOT NULL DEFAULT 1000`. The tenant is available two lines above the call site (`tenantIDVal := clientTenantID(client)`, `service_sms_login.go:120`) and is correctly used for the provider lookup at line 170.

The scope string is also `"global"`, so even if a limit were resolved, one tenant's traffic would consume another tenant's budget.

## Impact / failure scenario
`POST /api/v1/sms-login/send` is unauthenticated, takes an attacker-supplied phone number, and (for any number belonging to an active user in the resolved tenant) dispatches a real SMS through the tenant's provider. With AUN-002 (no working per-phone throttle) and AUN-003 (no strict per-IP limiter on this route), the remaining control was this budget — and it is inert. An attacker can drive unbounded billable SMS traffic: direct cost to the operator/tenant, carrier reputation damage, and SMS-pumping revenue fraud (attacker-controlled premium ranges, where the numbers need only belong to accounts they themselves registered).

## Root cause
A placeholder `0` left in the call where the resolved tenant id belonged, combined with a lookup helper that silently converts "no configuration found" into "no limit" instead of a safe default.

## Recommended fix
- Pass `tenantIDVal` instead of `0`, and scope the budget key per tenant (`fmt.Sprintf("tenant:%d", tenantIDVal)`) rather than `"global"` — or enforce both a per-tenant and a global ceiling.
- Make the lookup fail safe: when no `sms_config` row exists, fall back to the column default (1000) rather than 0/unlimited.
- Apply the same guard to the other unauthenticated-reachable SMS senders so one path cannot be used to bypass another's budget (`internal/mfa/service_mfa.go:1105` `SendStepUpSMS`, `:1164` `EnrollSMS`, `internal/user/service_account.go:986` `SendPhoneVerification`).

## Acceptance criteria
- [ ] `SendOTP` passes the resolved tenant id to the budget lookup and to the budget scope key.
- [ ] A tenant with no `sms_config` row gets the documented default limit, not unlimited.
- [ ] Exceeding the limit rejects the send before the provider is invoked, and emits a security event.
- [ ] Tenant A's SMS traffic cannot exhaust tenant B's budget.

## Tests to add
- `internal/authn/service_sms_login_test.go`: stub `smsDailySendLimit` and assert it is called with the client's tenant id, not 0.
- `internal/authn/service_sms_login_test.go`: with limit N, the N+1th send is rejected and `newSMSProvider`/`Send` is not called.
- `internal/platform/security/security_test.go`: budget keys are per-scope and do not collide across tenants.

## Related
- AUN-002, AUN-003 — the other two missing controls on the same endpoint.
- Area 05 (platform infra) owns `CheckAndRecordSMSDailyBudget` and its in-memory fallback.
