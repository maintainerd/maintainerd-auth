# IDP-003: Account-link confirmation is a transferable URL bearer and collisions don't require a verified upstream email — an attacker can get a victim to attach the attacker's upstream identity to the victim's account in one click

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`provisionUser`, `ResolveBrokerUser`), `internal/oauth/service_broker.go` (`HandleCallback`), `internal/authn/service_account_link_request.go` (`Confirm`), `web/identity/src/pages/account-link/AccountLinkPage.tsx` |
| Standard | RFC 9700 (OAuth 2.0 Security BCP) §4.7 CSRF / account-linking CSRF; OWASP ASVS V3.5; NIST SP 800-63C §5 (federation binding) |

## Summary
When a brokered login's upstream email matches an existing local account, the server creates an account-link request and redirects the *initiating* browser to `/account-link?token=…&email=…&broker_session=…`. That confirmation value is a plain bearer: it is not bound to the browser that ran the upstream login, and the only check at confirmation is that *whoever confirms* is signed in as the existing account. Because the collision check deliberately ignores the upstream `email_verified` flag, an attacker can create an upstream account using the victim's address (unverified), harvest the link URL, and send it to the victim. When the victim clicks "Link account", the attacker's upstream identity is permanently attached to the victim's account and the attacker signs in as the victim from then on.

## Evidence
Collision is raised on any upstream email, verified or not (design comment explicitly drops the verified requirement):
`internal/idp/service_federation.go:1511-1531`
```go
// ... The upstream email's verified flag is therefore intentionally NOT required here ...
// That interactive re-authentication is the real ownership proof ...
if email != "" {
	existing, err := txUserRepo.FindByEmailAndTenantID(email, idp.TenantID)
	...
	if existing != nil {
		return nil, false, &errEmailCollision{ ... providerSub: externalSub, providerEmail: email, ... }
```
The confirmation value leaves the server in a URL that works in any browser:
`internal/oauth/service_broker.go:375-379`
```go
linkURL := shared.FrontendURL(shared.FrontendSurfaceIdentity, linkTenantName, linkTenantIsSystem, "/account-link") +
	"?token=" + url.QueryEscape(resolved.AccountLinkToken) +
	"&provider=" + url.QueryEscape(resolved.AccountLinkProvider) +
	"&email=" + url.QueryEscape(resolved.AccountLinkEmail) +
	"&broker_session=" + url.QueryEscape(session.OAuthBrokerSessionUUID.String())
```
Confirmation only proves the *confirmer* owns the local account — not that the confirmer started this upstream login:
`internal/authn/service_account_link_request.go:151, 174`
```go
if req.TenantID != authTenantID || req.ExistingUserID != authUserID {
	return nil, apperror.NewForbidden("you must be signed in to the account being linked")
}
...
if err := s.linker.LinkIdentity(req.TenantID, req.ExistingUserID, req.IdentityProviderID, req.ProviderName, req.ProviderSubject, ...
```
The UI shows the victim their own email and a single button (`AccountLinkPage.tsx:95-101`: "Your {provider} account uses {email} which is already registered. Sign in to confirm you own this account and link them."), and calls `confirmAccountLink(token)` **before** `resumeBrokerSession` (`AccountLinkPage.tsx:29`), so the link persists even if the 10-minute broker session has expired — the window is the 15-minute link TTL.

Contrast: the settings-initiated link flow explicitly binds the request to the user who started it as "the account-linking CSRF defence" (`internal/idp/service_identity_link.go:63-67`). The broker collision path has the inverse binding gap. `plan/auth/README.md` lists "Broker browser-binding cookie" as open and still describes linking as "verified-email collision → login-then-link", which the code no longer enforces.

Attack chain:
1. Attacker registers at a connected upstream that allows unverified emails (Auth0/Cognito database users, an external Maintainerd instance, Microsoft multi-tenant — see IDP-007) using `victim@corp.com`.
2. Attacker starts `/authorize?idp_hint=<that IdP>` in their own browser → upstream login → `HandleCallback` → redirect to `/account-link?token=T…`.
3. Attacker sends that URL (on the tenant's genuine identity domain) to the victim within 15 minutes.
4. Victim, signed in, clicks "Link" → `Confirm` passes (`ExistingUserID == victim`) → attacker's `(provider, sub)` is linked to the victim.
5. Attacker signs in via the upstream as themselves → resolves to the victim's account.

## Impact / failure scenario
Persistent account takeover with one click of social engineering; works against admins. The victim is shown their own email, which makes the prompt look legitimate. The upstream email (PII) is also placed in a URL query string (browser history, access logs, Referer).

## Root cause
Two compounding decisions: (a) the link request is a bearer value carried in a URL rather than state bound to the browser/session that completed the upstream login; (b) the "re-authentication is the ownership proof" argument only proves ownership of the *local* account, never that the same person controls the *upstream* identity.

## Recommended fix
1. Bind the pending link to the initiating browser: set a `__Host-` HttpOnly cookie (or reuse the broker browser-binding cookie planned for `StartBroker`) with a hash of the link value at `HandleCallback`, and require it at `/account-link/{token}/confirm` and `BrokerResume`. A link opened in another browser must fail.
2. Only offer link-on-collision when the upstream asserts `email_verified=true` (or the provider is an enterprise/SAML IdP proven authoritative for that domain); otherwise refuse with a generic "sign in and link from account settings" (the settings flow in `service_identity_link.go` is already CSRF-safe).
3. Show the upstream identity (issuer + subject/username) on the confirm page, not just the email, and drop `email`/`provider` from the URL (fetch details over an authenticated call).
4. Perform `LinkIdentity` + `MarkConfirmed` atomically (conditional `UPDATE … WHERE status='pending'`) to avoid double-confirm races.
5. Notify the account's email when a new external identity is linked.

## Acceptance criteria
- [ ] A link generated in browser A cannot be confirmed from browser B, even by the correct local account.
- [ ] Brokered logins with an unverified upstream email never produce an account-link request.
- [ ] The link URL contains no PII.
- [ ] Linking a new identity sends a notification to the account owner.

## Tests to add
- `service_account_link_request_test.go`: confirm without/with mismatched binding cookie → 403.
- `service_federation_test.go`: `ResolveBrokerUser` collision with `email_verified=false` → no `AccountLinkToken`, error returned.
- Handler test for `/account-link/{token}/confirm` requiring the binding.
- Identity SPA test: page does not render email from the query string.

## Related
- AUN-009 (area 03) — the same link value is stored unhashed at rest.
- OAU-006 (area 02) — broker callback skips consent/PKCE/policy for the app leg.
- IDP-007 (Microsoft multi-tenant mutable email) and IDP-010 (SAML email trust) supply attacker-controlled upstream emails.
- IDP-001 (`FindLinkedUserID` is slug-keyed).
- Area 02 (OAuth flows) — broker browser-binding cookie for `StartBroker`/`HandleCallback` login CSRF.

## Fix 2026-11-28
**Changed (recommendation 2).** `provisionUser` (`internal/idp/service_federation.go`) offers an account link on an email collision only when the upstream vouches for the email (`resolveFederatedEmailVerified`: an explicit `email_verified`, or an enterprise/SAML provider that omits it; Microsoft only with `xms_edov`, see IDP-007). Otherwise it returns 409 "an account with this email already exists; sign in with it and link this provider from your account settings" and creates no link request. The settings flow (`StartIdentityLink`) is already bound to the user who started it. The same rule applies on the concurrent-insert path. This covers every federation flow (broker, token exchange, OAuth2 callback, SAML, Mode B). The broker maps the 409 to `access_denied` with that reason.

**Behaviour change.** A user whose upstream sends `email_verified=false` (for example an Auth0 database user) and whose email matches an existing account no longer gets the one-click link. They sign in and link from account settings.

**Left open.**
- Recommendation 1 (bind the link to the browser) and 4 (atomic confirm) need `authn.accountLinkRequestService.Confirm` and its handler in `internal/authn`, which another fixer is editing.
- Recommendation 3 (no email/provider in the URL) needs `AccountLinkPage.tsx` to fetch the details instead.
- Recommendation 5 (notify the owner) is not done.
- Note: SAML providers are still trusted on an omitted flag regardless of the email-domain allow-list (IDP-010).

**Test** (fails without the fix): `TestFederationServiceProvisionUser_UnverifiedEmailCollisionRefusesLink`. It replaces `..._UnverifiedEmailSurfacesCollision`, which asserted the old behaviour. Two collision tests now send an explicit verified email.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (recommendation 4, branch `worktree-agent-a0cc963cf0d85887d`, commit `fcd71289`).** `accountLinkRequestService.Confirm` (`internal/authn/service_account_link_request.go`) now claims the request before linking: `MarkConfirmed` flips the row only `WHERE status = 'pending'` and returns the rows changed. A confirm that gets 0 returns 409 "link request is no longer pending" and links nothing. Before, two concurrent confirms both passed the status check and both linked.
**Preserved.** The re-auth gate (caller must be the existing account), the different-user and expiry checks, and the idempotent link.
**Test** (fails without the fix): `TestAccountLinkService_Confirm/a_confirm_that_loses_the_race_links_nothing`.
**Left open.** Recommendation 1 (bind the link to the initiating browser with a `__Host-` cookie, checked at confirm and `BrokerResume`), 3 (drop `email`/`provider` from the URL; `AccountLinkPage.tsx` must fetch them), 5 (notify the owner when an identity is linked).

## Fix 2026-11-28 (sweep)
- Not changed this sweep. Each remaining item is a new feature or needs a schema change: browser-bound account linking (IDP-003), per-client exchange permission (IDP-015), SAML through /authorize (IDP-017), SP key pair/signing/encryption (IDP-018), erasure of the remaining PII tables (IDP-019, touches migrations/data), federated re-auth for deletion (IDP-020), avatar export (IDP-021), change notifications and send throttle (IDP-022), session-scoped SAML SLO (IDP-028), upstream access-token validation (IDP-029).

## Fix 2026-11-28 (sweep 4)
- Not changed. Binding the link to the initiating browser needs a `__Host-` cookie set when the broker starts (same-origin XHR from the identity app) and checked at `Confirm` in `internal/authn`, plus the account-link request ↔ broker session mapping; `AccountLinkPage.tsx` must fetch the details instead of reading them from the URL. Larger than this sweep allowed.

## Fix 2026-12-03
- **Browser binding (rec. 1):** `StartBroker` generates a binding secret, stores its SHA-256 on the broker session (`oauth_broker_sessions.browser_binding_hash`) and the authorize handler sets it as the httpOnly `__Host-broker_binding` cookie (30 min; `cookie.SetBrokerBindingCookie`). The idp_hint authorize call is the identity SPA's same-origin XHR, so the cookie lives on the login host, where confirm also runs. When the callback raises an account-link request, `HandleCallback` copies the session's binding hash onto it (`account_link_requests.browser_binding_hash`, via `AccountLinkVerifier.BindLinkToBrowser`). `Confirm` and the new `GET /account-link/{token}` answer only when the caller's cookie matches (constant-time). Anything else, including a request with no binding, gets one generic 403. A link forwarded to another browser is useless even if that browser is signed in as the victim.
- **No PII in URLs (rec. 3):** the link URL is `/account-link?token=…&broker_session=…`; `email`/`provider` are gone. `AccountLinkPage.tsx` reads provider, email and the upstream username (`preferred_username`/`name`/`login` claim) from `GET /account-link/{token}`, and shows "opened in a different browser" when that call fails (TS not compiled). The route is in `docs/openapi.yaml`; the route golden gains it (RequireFirstPartyClient + rate limit; no guard lost).
- **Atomic confirm (rec. 4):** the compare-and-set claim was already there; now a failed identity link reverts the claim (`RevertConfirmed`), so a confirmed request always has its identity.
- **Owner notice (rec. 5):** confirming a link emails the account holder (`NoticeIdentityLinked`, from the app-layer linker); self-service and admin links already do (IDP-005).
- Rec. 2 (verified email only) was done earlier.
- DB: `ALTER TABLE account_link_requests ADD COLUMN browser_binding_hash VARCHAR(64); ALTER TABLE oauth_broker_sessions ADD COLUMN browser_binding_hash VARCHAR(64);`
- Tests: `TestAccountLinkService_BrowserBinding/*` (another browser cannot confirm, an unbound request never confirms, a failed link reverts, describe only to the bound browser), `TestOAuthAuthorizeService_HandleCallback_AccountLinkIsBrowserBound`, `TestOAuthAuthorizeHandler_Authorize_BrokerStart/idp_hint_sets_the_broker_binding_cookie`. Existing confirm tests now send the binding.
