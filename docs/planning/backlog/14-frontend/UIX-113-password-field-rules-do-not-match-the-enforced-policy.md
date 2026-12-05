# UIX-113: Password field rules do not match the enforced policy (strength score, identity words, fallback), and reset forms are not password-manager friendly

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | UX / Parity |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/components/form/passwordRules.ts`, `web/identity/src/components/form/PasswordRequirements.tsx`, `web/identity/src/lib/validations/authSchema.ts`, `web/identity/src/pages/reset-password`, `web/identity/src/pages/login/components/LoginPasswordChangeStep.tsx`, `internal/platform/security/password_policy.go`, `internal/secpolicy/defaults_setting.go` |
| Standard | NIST SP 800-63B §5.1.1.2; OWASP ASVS V2.1; WHATWG autocomplete |
| Found | Frontend audit 2026-12-03 |

## Summary
`passwordRules.ts` mirrors length and character classes exactly (same symbol regex as `internal/platform/security/security.go:192`). It does not show what the backend also enforces:
- `min_strength_score` (seeded default **2**, `defaults_setting.go`): users see "password strength score 1 is below the required minimum of 2" from the server.
- "must not contain your email / username" (`password_policy.go:525-530`).
- Common-password and HIBP rejections arrive as raw sentences.
- Fallback when `password_config` is absent: SPA min 12, no classes (`passwordRules.ts:20`); backend fallback min 8 with upper, lower, digit and special all required (`password_policy.go:41-53`). The checklist can say "OK" for a password the server refuses.
- Reset and forced-change forms have no `username` field, so password managers cannot attach the new password to the account.

## Impact
Trial-and-error password setting at registration, reset and forced change, the moments with the highest drop-off.

## Recommended fix
1. Backend: expose the effective policy (after fallback) on bootstrap and registration context; never omit fields.
2. SPA: one rule engine generated from that policy: length, classes, "doesn't contain your email/username" (client-side check with the known identifier), and a strength meter (zxcvbn-ts, same scoring family as the backend or a backend `POST /password/check` returning score + reasons, rate-limited).
3. Server rejections map to rule ids (`code: password_policy`, `rule: strength|common|breached|history|context`) shown against the checklist (UIX-104).
4. Hidden `<input autocomplete="username" value={identifier} readOnly hidden>` on reset and forced-change forms.

## Acceptance criteria
- [ ] With seeded defaults, a password the checklist marks complete is accepted by the server (except breach/history).
- [ ] Server-only rejections show a human sentence next to the field.
- [ ] Password managers offer to update the saved password after reset.

## Tests to add
- Rule-engine table tests from the policy; a contract test that the SPA and Go agree on a fixture list of passwords.

## Related
AUN-022, UIX-101, UIX-104.

## Fix 2026-12-03
Root cause: the checklist evaluated only length and character classes; the server also enforces `min_strength_score` (seeded 2), common passwords and context words, so users met raw server sentences after submit. (The fallback mismatch in the ticket is not real on this code: `GetPasswordConfig` normalizes with the seeded defaults, min 12 and no classes, which is what the SPA falls back to.)

Changes:
- Backend: `POST /password/check?client_id=` (`LoginHandler.PasswordCheckPublic`, `loginService.CheckPassword`, `internal/authn/password_check.go`) applies the tenant's effective policy (`secpolicy.LoadPasswordPolicy`, the one registration/reset/change enforce) through `ValidatePasswordPolicyForUser` with the given email/username, HIBP off (no breach oracle, no outbound call), and returns `{valid, message, strength_score, min_strength_score}`. The password is never logged. Mounted in the login public group (same IP/auth-endpoint limits as `/login`). OpenAPI + route golden updated.
- SPA: `components/form/usePasswordCheck.ts` (debounced, only once the local rules pass) and `PasswordRequirements` now show "Hard to guess" from the server score and any other server refusal in its words ("Password must not contain your email address"); the breach note shows only when `check_hibp` is on; each row has a screen-reader "(met)/(not met)". Identity is passed by registration (typed email), change password (account email) and the forced-change step (sign-in identifier). The forced-change step has the hidden `autocomplete="username"` input (UIX-101).

Tests: Go `TestCheckPassword_UsesTheEnforcedPolicy` (seeded defaults: weak refused on strength, email local part refused, a long passphrase accepted), `TestLoginHandler_PasswordCheckPublic`; SPA `components/form/PasswordRequirements.test.tsx` (no server call before local rules pass; strength tick and context refusal from the server; weak password not ticked).

## Fix 2026-12-04
No code change. The reset form already shows the enforced policy: `ResetPasswordForm` renders `PasswordRequirements` with the tenant `password_config`, and `PasswordRequirements` asks `POST /password/check` for the strength score once the local rules pass. What is left needs the backend: the signed reset URL (`client_id|tenant_id`, `expires`, `sig`, `token`) and `POST /reset-password` expose no email/username for the token, and there is no endpoint to look it up. Backend must expose it — e.g. sign the account email into the reset link, or a rate-limited `GET /reset-password/context` that validates the signed URL and returns the identifier — then the form can add `<input autocomplete="username" hidden readOnly>` and pass `identity` to `PasswordRequirements`.

**Tests:** none (no change).

**DB:** none

## Fix 2026-12-05
Backend: new public `POST /reset-password/context` (`ResetPasswordHandler.ResetPasswordContextPublic`, `resetPasswordService.ResetPasswordContext`). It takes the signed reset-link query verbatim (`client_id`, `token`, `expires`, `sig`, optional `request_id`) and returns `{username, email}` for the account the link resets. The token is only read, never spent (the lookup is shared with `ResetPassword` as `findResetAccount`, read-only). An unknown, expired, revoked or spent token, a user in another tenant, a missing user and an inactive account all answer the same 401 "Invalid or expired reset link"; a bad signature answers 400 with the same text. Mounted in the credential route group (10 req/min per IP, IP restriction, maintenance and tenant-status gates, like `/reset-password`), plus the per-token lockout `/reset-password` uses; responses are `Cache-Control: no-store`. OpenAPI and route golden updated.
Identity: `ResetPasswordForm` calls it on load, fills a hidden `<input autocomplete="username">` (username, else email), names the account in the subtitle, and passes `{email, username}` to `PasswordRequirements`, so `/password/check` runs the enforced policy's context rule ("must not contain your email/username"). A 400/401 shows the "Invalid reset link" page at once; any other failure (rate limit, network) keeps the form without the account name. Nothing left on this ticket.

**Tests:** Go `TestResetPasswordService_ResetPasswordContext` (live link returns the account with no write; six unusable cases give the identical error; DB failure stays internal), `TestResetPasswordHandler_ResetPasswordContextPublic` (unsigned/incomplete link, token lockout 429, dead link, success + no-store), `GOMAXPROCS=2 go test -p 1 -count=1 ./internal/authn`; real DB `GOMAXPROCS=2 go test -p 1 -count=1 -tags integration -run 'TestResetPasswordContext_ReadsWithoutSpending' ./tests/integration/` (two reads leave the token usable, the reset then succeeds, spent/expired/unknown answers are byte-identical); vitest `src/pages/reset-password/components/ResetPasswordForm.test.tsx`.

**DB:** none
