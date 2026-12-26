# ARC-007: The error contract is applied unevenly — raw errors from services, handlers deciding HTTP status from `err.Error()`, internals echoed to clients

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Consistency · Security-relevant design |
| Severity | Medium |
| Confidence | Confirmed |
| Component | `internal/oauth/{handler,service}_signing_key.go`, `internal/notifier`, `internal/auditlog`, `internal/idp`, `internal/platform/middleware`, `internal/platform/response`, `internal/platform/apperror` |

## Summary
The happy design is good and widely used: services return `apperror` types (≈1,600 constructor calls in service files) and handlers call `HandleServiceError`/`ToGRPCError`. It is broken in the places that bypass it:
- `oauth/service_signing_key.go` returns `fmt.Errorf` for a business refusal, so its handler maps **every** error, DB failures included, to 409 and returns `err.Error()`.
- notifier services return raw repository errors and rely on the catch-all 500.
- auditlog writes hand-made 500s without logging.
- JWT and session middleware put the parser's `err.Error()` into the response `details`.
- `response.ValidationError` echoes `err.Error()` for any non-ozzo error.
- REST and gRPC classify the same error differently (ARC-006).

Clients therefore see inconsistent codes, and internals can leak.

## Evidence
Business refusal as `fmt.Errorf`, translated by string (`internal/oauth/service_signing_key.go:160-173` → `internal/oauth/handler_signing_key.go:53-58`):
```go
	keys, err := s.repo.FindActiveByTenantID(0)
	if err != nil {
		return err
	}
	…
		return fmt.Errorf("refusing to retire the last active signing key; rotate first")
// handler
	if err := h.keySvc.Retire(r.Context(), kid); err != nil {
		// The service refuses to retire the last active key; that is a caller
		// error, not a server fault, so it must not be reported as a 500.
		resp.Error(w, http.StatusConflict, err.Error())
```
The parser error is echoed to unauthenticated callers (`internal/platform/middleware/jwt_middleware.go:113-116`):
```go
	rawClaims, err := jwt.ValidateAccessTokenWithContext(r.Context(), token)
	if err != nil {
		resp.Error(w, http.StatusUnauthorized, "Invalid or expired token", err.Error())
```
Contrast with the reference path (`internal/platform/response/response.go:199-205`): internal errors are logged with the request logger and the client gets the fallback message.

## Target pattern
TARGET-ARCHITECTURE R9.
- Services return only `apperror` kinds. Business refusals are `NewConflict`/`NewValidation`/`NewForbidden`, and driver errors are wrapped with `NewInternal(reason, err)`.
- Handlers never branch on, or print, `err.Error()`.
- One `apperror.Classify` drives both mappers.
- `ValidationError` returns field errors for ozzo and a generic message otherwise.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/oauth/service_signing_key.go:111,161-173,213,228-238` | `fmt.Errorf` + raw repo error from a service | ✅ Done |
| 2 | `internal/oauth/handler_signing_key.go:57` | any error → 409 with `err.Error()` | ✅ Done |
| 3 | `internal/platform/middleware/jwt_middleware.go:115,122` | `err.Error()` in 401 details (TOK-018) | ✅ Done |
| 4 | `internal/platform/middleware/session_middleware.go:112` | `err.Error()` as 401 message | ✅ Done |
| 5 | `internal/iam/handler_authorization.go:58` | MRN parser `err.Error()` in 400 details | ✅ Done |
| 6 | `internal/platform/response/response.go:126` | `ValidationError` echoes non-ozzo `err.Error()` | ✅ Done |
| 7 | `internal/notifier/service_email_config.go:92,115,144,173,189`, `service_sms_config.go` | raw repo/crypto errors, 0 `apperror` | ✅ Done |
| 8 | `internal/auditlog/handler_management_audit_log.go:79-82,115-122` | hand-written 500/404 without `HandleServiceError`; nothing logged | ✅ Done |
| 9 | `internal/idp/service_federation.go:102,1341-1366,2149-2199`, `service_identity_link.go:257` | `fmt.Errorf` in service (12) | ✅ Done |
| 10 | `internal/oauth/service_device.go:488`, `service_ciba.go:435` | `fmt.Errorf` in service | ✅ Done |
| 11 | `internal/mfa/service_webauthn.go:93,102`, `internal/user/service_account.go:293`, `internal/iam/service_permission.go:303`, `internal/setup/service_setup.go:513`, `internal/authn/service_client.go:36` | `fmt.Errorf`/`errors.New` in service | ✅ Done |
| 12 | `internal/secpolicy/validation_setting.go:50-55` | `fmt.Errorf` from a `Validate()` (other packages use ozzo errors) | ✅ Done |
| 13 | 175 × `resp.Error(w, http.StatusUnauthorized, "Tenant not found in context")` across handlers | a missing-middleware wiring fault reported as 401; copy-pasted literal | ✅ Done |
| 14 | `internal/platform/apperror/grpc.go:91-99` vs `response.go:187-205` | divergent classification (see ARC-006 #12) | ✅ Done |
| 15 | `internal/client`, `internal/iam`, `internal/user`, `internal/tenant`, `internal/mfa` services | `apperror` throughout | ✅ Done |

## How to enforce going forward
- `forbidigo` in `**/service_*.go`: `fmt\.Errorf|errors\.New` (allow `%w` only inside `apperror.NewInternal`).
- Semgrep: `resp.Error($W, $S, ..., $E.Error(), ...)` and `resp.Error($W, $S, $E.Error())` → error.
- Shared helper `middleware.RequireTenant(r) (*Tenant, bool)` that writes one canonical response, replacing the 175 literals.

## Related
TOK-018 (401s echo internal errors), OAU-015 (protocol endpoints with non-OAuth envelopes), IAM-023, ARC-006

## Fix 2026-12-05
Commits 1c45d990, 6aee525e. Rows 1, 2, 5, 6, 8, 10, 14 were done before; rows 3, 4 already fixed. This pass:
- Row 13: the 222 copies of `resp.Error(w, http.StatusUnauthorized, resp.Msg{Tenant,User}NotInContext)` (176 tenant, 46 user, 16 packages) are `resp.TenantNotInContext(w)` / `resp.UserNotInContext(w)`. The message constants are unexported, so a handler cannot write its own copy (the compiler is the rule). The helper logs the wiring fault (`slog.Error`). The status stays 401: moving it to 500 would change ~88 handler tests' "no tenant" cases and is a one-line decision in `response.notInContext` for the lead.
- Row 12: `secpolicy.DecodeSecuritySettingUpdateConfig` returns rule violations as `apperror.NewValidation`; a decode error (syntax, unknown key) stays a plain error. **Behaviour change:** `PUT /security-settings/{type}` with a broken rule now answers 400 with the rule ("min_length must be at least 1") instead of 400 "Invalid request body"; a malformed body is still "Invalid request body". Pinned by `TestSecuritySettingHandler_UpdatePasswordConfig_NamesTheBrokenRule`.
- Row 11 (`authn/service_client.go`): `ErrClientTenantMismatch` is an `apperror.NewUnauthorized` instead of `errors.New`. **Behaviour change:** SMS login wrapped it in `NewInternal`, so a client of another tenant on a tenant host was a 500; it is now 401 like the other public auth paths. Pinned in `TestResolvePublicClient_Subdomain_MismatchedClientHardRejects` (Classify of the bare and the wrapped sentinel). The other row-11 sites were already `apperror` or internal-only.
- Row 7: notifier email/SMS config services wrap repository and encryption errors in `apperror.NewInternal` (same 500).
- Row 9: `idp/service_identity_link.go:256` `randomURLToken` is wrapped by every caller in `NewInternal`; left.

**Tests:** unit: platform/response, secpolicy, authn, notifier, and every package the helper swap touched (auditlog, authevent, branding, client, event, federation, iam, idp, invite, mfa, notifier, platform/middleware, tenant, user, webhook), tests/arch.

**DB:** none

## Fix 2026-12-26
- The part that reached clients: a failed lookup was answered as not found or unauthorized (PLT-054).
- Rows 9, 10 and 11 stay as they are: the `fmt.Errorf` left in services never reaches a client. `oauth/service_device.go` and `service_ciba.go` return it from email rendering, which logs it; `mfa/service_webauthn.go` from the constructor, which stops the boot; `idp/service_federation.go` puts it in the connection-test result the admin asked for.
