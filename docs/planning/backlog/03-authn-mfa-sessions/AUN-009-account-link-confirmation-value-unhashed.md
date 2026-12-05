# AUN-009: The account-link confirmation value is stored unhashed, unlike every other bearer credential in the codebase

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_account_link_request.go`, `internal/authn/model_account_link_request.go`, `internal/authn/repository_account_link_request.go` |
| Standard | OWASP ASVS v4 V2.5.5 / V6.2.x (credentials at rest); OWASP "Forgot Password" Cheat Sheet (store only a digest of the recovery identifier) |

## Summary
A pending social-login account-link request stores its 32-byte confirmation value verbatim in `account_link_requests.confirmation_token`, and the lookup compares the raw value. Every other user-facing bearer credential in this codebase is hashed at rest — password reset, magic link and email verification all store `hashUserBearerToken(...)`, and trusted-device and OTP values store `crypto.HashAuthorizationCode(...)`. Anyone with read access to this one table (a backup, a replica, a slow-query log, a read primitive from an injection elsewhere) obtains live, redeemable link values.

## Evidence

Stored raw — `internal/authn/service_account_link_request.go:87`
```go
	token, err := crypto.GenerateRandomString(accountLinkTokenBytes)
	...
	req := &AccountLinkRequest{
		...
		ConfirmationToken:  token,
```
Column is a plain unique string — `internal/authn/model_account_link_request.go:28`
```go
	ConfirmationToken      string         `gorm:"column:confirmation_token;type:varchar(255);not null;uniqueIndex"`
```
Looked up raw — `internal/authn/repository_account_link_request.go:49`
```go
	err := r.DB().Where("confirmation_token = ?", token).First(&req).Error
```

The contrast with the siblings is explicit:
- `internal/authn/service_forgot_password.go:151` — `Token: hashUserBearerToken(resetToken)`
- `internal/authn/service_magic_link.go:153` — `Token: hashUserBearerToken(token)`
- `internal/authn/service_email_verification.go:161` — `otpHash := crypto.HashAuthorizationCode(otp)`
- `internal/mfa/service_mfa.go:1820` — `DeviceTokenHash: crypto.HashAuthorizationCode(raw)`

Mitigating factor, which is why this is Medium and not High — redemption also requires being authenticated as the account being linked (`service_account_link_request.go:151`):
```go
	if req.TenantID != authTenantID || req.ExistingUserID != authUserID {
		return nil, apperror.NewForbidden("you must be signed in to the account being linked")
	}
```
The TTL is 15 minutes (`:19`), and `Confirm` rejects non-pending (`:139`) and expired (`:145`) requests.

## Impact / failure scenario
Anyone with read access to `account_link_requests` holds redeemable confirmation values for the 15-minute window. Paired with any stolen-session condition on the victim's account, the value lets an attacker attach their own external IdP identity to the victim's account — a persistent takeover path, because that external identity then authenticates the account directly without the password. It also means the table cannot be handed to support or analytics tooling without being treated as a credential store.

## Root cause
A newer flow was added without picking up the package's existing at-rest hashing helper; the unique index on the raw column made the verbatim storage look deliberate.

## Recommended fix
- Store `hashUserBearerToken(token)` (the same SHA-256 helper the sibling flows use), keep the unique index on the digest, and hash the presented value inside `FindByToken`. The value is 32 random bytes, so an unsalted digest is appropriate — the same reasoning the reset and magic-link flows already rely on.
- Rename the column to `confirmation_token_hash` in the canonical create migration (migrations are create-only pre-release per `docs/contributing/database-migrations.md`).
- While here: `AccountLinkRequestRepository.MarkUsed` is declared (`repository_account_link_request.go:26`) but `Confirm` calls `MarkConfirmed` instead — confirm whether `MarkUsed` has any caller and delete it if not.

## Acceptance criteria
- [ ] `account_link_requests` contains only a digest; the plaintext exists solely in the link handed to the user.
- [ ] `FindByToken` hashes before lookup and still resolves a valid request.
- [ ] Expiry, pending-only and "already linked to another user" guards are unchanged.
- [ ] No unused repository method is left behind.

## Tests to add
- `internal/authn/service_account_link_request_test.go`: `Initiate` persists a value different from the one it returns.
- `internal/authn/service_account_link_request_test.go`: `Confirm` succeeds with the returned value and fails when given the stored digest.
- `internal/authn/repository_account_link_request_test.go`: lookup by digest.

## Related
- Area 04 (IdP federation & user management) owns the upstream collision detection that calls `Initiate`, including whether an *unverified* provider email may reach this flow at all.

## Fix 2026-11-28
Commit ddcbbfb1. `accountLinkRequestService.Initiate` stores `hashUserBearerToken(token)` in `account_link_requests.confirmation_token` and returns a copy that carries the raw value for the broker redirect. `AccountLinkRequestRepository.FindByToken` hashes the presented value, so both lookups (the authn confirm and the OAuth broker adapter) work unchanged. The column was not renamed, because the column name is shared by the model, the unique index and the partial index. `MarkUsed` is used by `internal/app/adapters_oauth_broker.go`, so it stays.
- Test: `TestAccountLinkService_Initiate` asserts the stored value is the digest of the returned raw value. It fails without the fix.
- DB: none (varchar(255) holds the 64-char digest). Pending link requests created before the deploy stop resolving. They expire in 15 minutes anyway.
