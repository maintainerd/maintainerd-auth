# IDP-035: A password-less (social/SAML) user can unlink their only external identity and lock themselves out

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code and UI; not run) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`UnlinkIdentity`, `AdminUnlinkIdentity`), `web/identity/src/pages/account/identities/LinkedIdentitiesPage.tsx` |
| Standard | Account-recovery good practice (Keycloak refuses to remove the last federated link when the user has no password) |
| Found | Re-audit 2026-11-28 |

## Summary
Users created by JIT from Google/GitHub/SAML have no password. The unlink endpoint only refuses the built-in identity; it does not check that the user keeps some way to sign in. Unlinking the only external identity leaves an account that cannot sign in, and the next login through the same provider is treated as an email collision that asks the user to sign in to the account they just lost access to.

## Evidence
- `internal/idp/service_federation.go:787-846` (`UnlinkIdentity`): finds the identity, refuses only `isSystemBuiltinIdentity`, then deletes it. No check of `users.password` or of other remaining external identities. Same in `AdminUnlinkIdentity` (`:849-926`).
- JIT users are created with no password: `internal/idp/service_federation.go:1572-1580` (`newUser` has no `Password`).
- Re-login after unlink: identity lookup misses (`:1257`), `provisionUser` finds the same email and returns `errEmailCollision` (`:1525-1540`), which becomes an account-link request that must be confirmed by signing in as the existing account (`:1291-1319`).
- UI offers "Unlink" for every non-built-in identity with no warning (`web/identity/src/pages/account/identities/LinkedIdentitiesPage.tsx:38-45`, `:117`, `:194-195`).

## Impact / failure scenario
A user who signed up with Google clicks "Unlink" on Google in account settings. They are now unable to sign in. Recovery works only if the tenant allows forgot-password and email delivery is configured (`internal/authn/service_forgot_password.go:116-130` does not require an existing password); otherwise an admin must intervene.

## Root cause
The unlink rule protects only the built-in identity, which for federated users carries no credential.

## Recommended fix
In `UnlinkIdentity` (self-service) refuse with a clear validation error when, after the unlink, the user would have no password, no passkey and no other external identity. Show the same rule in the UI (disable the button with a hint "set a password first"). Keep: unlinking when another sign-in method remains, the built-in-identity guard, events and audit. Leave `AdminUnlinkIdentity` allowed (admins may intentionally cut a provider) but return a warning flag. Open question for the owner: should admin unlink also be blocked?

## Acceptance criteria
- [ ] Self-service unlink of the last sign-in method returns 400 with an actionable message.
- [ ] Unlink still succeeds when the user has a password, a passkey, or another linked provider.
- [ ] The identity app explains why the button is disabled.

## Tests to add
- `service_federation_test.go`: password-less user with one external identity → unlink refused; same user with a password → unlink allowed.
- UI test for the disabled state on `LinkedIdentitiesPage`.

## Related
- IDP-003 (account-link confirmation flow used on re-login), IDP-020 (password-less users cannot delete their account).

## Fix 2026-11-28
- `UnlinkIdentity` (self-service, `internal/idp/service_federation.go`) now calls `refuseLastSignInMethod`. It allows the unlink when the user keeps another non-built-in identity or has a password; otherwise it returns 400 with an actionable message: set a password with "Forgot password" on the sign-in page, or connect another account first. Passkeys do not count, because they are MFA-only here (there is no passkey primary login). Magic-link/SMS login was not counted either, because it is tenant-optional; refusing is the safe side.
- Preserved: the built-in-identity guard, events, audit, and the unlink when another method remains. `AdminUnlinkIdentity` is unchanged (still allowed, per the ticket's open question; no warning flag added).
- Identity app (`web/identity/src/pages/account/identities/LinkedIdentitiesPage.tsx`): the only connected account shows a hint explaining the rule, and a refused unlink shows the API's message in the existing error toast. The button is not disabled, because the page cannot tell whether the user has a password (IdentityDTO carries no such flag). Not type-checked or run (no npm here).
- Tests: `TestFederationService_UnlinkIdentity_KeepsASignInMethod` (3 sub-tests). The refusal sub-test fails with the check removed. Existing `TestFederationService_UnlinkIdentity` success cases now give the user a password.
