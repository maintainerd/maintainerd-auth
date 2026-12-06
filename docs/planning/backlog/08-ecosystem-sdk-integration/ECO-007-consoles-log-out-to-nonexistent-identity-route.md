# ECO-007: Core and Secret consoles build their identity URLs by hand and get them wrong: logout goes to a route that does not exist, and the Secret console's documented config points `/authorize` at the API host

| Field | Value |
|---|---|
| Status | 🟨 Partial — auth half done (`/end-session` alias); console fixes in core and maintainerd-secret deferred until core is built (ADR-0006) |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code; routes enumerated in the identity SPA) |
| Mode | Ecosystem |
| Component | maintainerd `web/console/src/auth/oauthClient.ts`; maintainerd-secret `web/console/src/auth/oauthClient.ts`, `src/services/api/config.ts`, `public/config.js`; maintainerd-auth `web/identity/src/App.tsx` |
| Standard | OIDC RP-Initiated Logout 1.0 §2 |

## Summary
Because discovery's front-channel endpoints are unusable (ECO-001), each first-party console hand-assembles `{identity origin}/authorize` and `{identity origin}/end-session`. The hosted identity SPA has no `/end-session` route (only `/oauth/end-session` and `/oauth/end_session`), so console logout lands on the NotFound page. The IdP session is never ended, and the next sign-in is a silent SSO. The Secret console's runtime-config template additionally fills its "issuer" from the service's `AUTH_ISSUER`, which by design is the API host (`identity-api…`). On that host `/authorize` does not exist, so the standalone-runbook console cannot sign in.

## Evidence
`maintainerd/web/console/src/auth/oauthClient.ts:267-274`:
```ts
export function endSessionUrl(identity: IdentityConfig, idTokenHint: string | null): string {
  ...
  return `${identity.identityBaseUrl}/end-session?${query.toString()}`
```
`maintainerd-secret/web/console/src/auth/oauthClient.ts:197`: `` return `${identity.issuerUrl}/end-session?...` ``.

`maintainerd-auth/web/identity/src/App.tsx:92-93,121`. The only end-session routes are `/oauth/end_session` and `/oauth/end-session`, and the catch-all is `<Route path="*" element={<NotFoundPage />} />`.

`maintainerd-secret/web/console/src/services/api/config.ts:94-97`:
```ts
// ... The issuer is Auth's hosted identity origin, which is
// the same value the service enforces as AUTH_ISSUER.
const issuerUrl = trimSlash(setting('AUTH_ISSUER', 'VITE_OAUTH_ISSUER_URL'))
```
`maintainerd-secret/web/console/public/config.js:20-30` documents rendering `AUTH_ISSUER: "${AUTH_ISSUER:-}"` from the service environment. The service's `AUTH_ISSUER` must equal auth's `iss`: `https://identity-api.auth.maintainerd.local` in `maintainerd-dev/docker-compose.yml:534,734`. The dev compose itself warns against this (`docker-compose.yml:291-299`), but the console's code and template contradict that warning. `maintainerd-secret/web/console/src/auth/oauthClient.ts:74` then builds `` `${identity.issuerUrl}/authorize` ``.

## Impact / failure scenario
- An operator clicks "Sign out" in either console, lands on "Not found", and the IdP session survives. On a shared machine the next person who opens the console is silently signed in.
- A Secret operator following `config.js` sets `AUTH_ISSUER` once for both halves, and "Sign in" goes to `https://identity-api…/authorize`, which is 404.

## Root cause
The ECO-001 workaround is re-implemented per app with no shared, tested helper. The identity route contract (`/authorize` vs `/oauth/end-session`) is not published anywhere.

## Recommended fix
- Short term: change both consoles to `/oauth/end-session` and split the Secret console's identity-app origin from `AUTH_ISSUER` (a separate `AUTH_IDENTITY_URL` key), and fix the comment in `config.ts` and `config.js`.
- Add a `/end-session` alias route in the identity SPA for robustness.
- Long term: fix ECO-001 and have the consoles use discovery (via the JS SDK) instead of hand-built URLs.

## Acceptance criteria
- [ ] Logging out from the core console and the secret console ends the identity session (the next login prompts for credentials) and returns to `post_logout_redirect_uri`.
- [ ] The Secret console with `config.js` rendered from the service env signs in successfully.

## Tests to add
- Console unit tests asserting the logout URL path matches an identity route (a shared constant).
- An identity SPA route test for every path the consoles and SDK emit.

## Related
ECO-001, ECO-025.

## Fix 2026-11-28 (auth half)
Commit d3f300fc. The identity SPA serves `/end-session` as an alias of the end-session page (like `/authorize`), so consoles that build `{identity}/end-session` by hand end the IdP session instead of hitting NotFound. No route test exists in the identity app and npm was not run. Open: the console fixes in maintainerd and maintainerd-secret.

## Fix 2026-12-03
- With auth's `/end-session` alias (d3f300fc), the core console's hand-built `{identity}/end-session` reaches the end-session page.
- **Owner action (core)** `web/console/src/auth/oauthClient.ts:273`: build `${identity.identityBaseUrl}/oauth/end_session`, the path discovery advertises, so the console does not depend on the alias. Update `auth/identity.test.ts` to match. Not done: core's console files have uncommitted changes.
- **Owner action (maintainerd-secret)**, outside this pass: `web/console/src/auth/oauthClient.ts:197` should use `/oauth/end_session`. Split the identity origin from `AUTH_ISSUER` with a separate `AUTH_IDENTITY_URL` key in `services/api/config.ts:94-97` and `public/config.js`, and use it for `/oauth/authorize` (`oauthClient.ts:74`).

## Update 2026-12-06 (ADR-0006)
- **Deferred**: the remaining fixes are in core's console (not built yet) and maintainerd-secret. Contract for first-party consoles: an `spa` client in the root tenant created by `EnsureConsoleClient` ([`docs/integration/core.md`](../../../integration/core.md) §3), which uses discovery's `authorization_endpoint` and `end_session_endpoint`, never hand-built paths ([ADR-0006](../../../adr/0006-standalone-and-ecosystem-modes.md) §4).
