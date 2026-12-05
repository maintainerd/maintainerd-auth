# UIX-109: Consent screen is below hosted-UI standard: raw scope strings, no client identity, no account switch, errors in toasts

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | UX / Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `web/identity/src/pages/oauth/consent/OAuthConsentPage.tsx`, `web/identity/src/services/api/oauth/types.ts`, `internal/oauth/types.go` (`OAuthConsentChallengeResponseDTO`) |
| Standard | Auth0 / Keycloak consent screens; OAuth 2.0 Security BCP §4.15 (consent shows client identity) |
| Found | Frontend audit 2026-12-03 |

## Summary
Since `23c11e90` consent decides which API permissions a third-party client gets, but the screen shows only `client_name` and a list of raw scope identifiers in monospace (`openid`, `offline_access`, `orders:write`). It does not show the client's logo, website, privacy and terms links, the redirect host, the target API (audience), which account is signing in, or a "not you?" option. A submit failure (single-use challenge, `d6a8b21e`) appears in a 5-second toast and the buttons re-enable on a dead challenge.

## Evidence
- `OAuthConsentPage.tsx:67-100`; `submitOAuthConsent` error → `showError(err)` (`:40-42`).
- `internal/oauth/types.go:105-112`: the DTO has `challenge_id, client_name, client_id, scopes, redirect_uri, expires_at` only.

## Impact
Users cannot judge what they grant; a look-alike client name is indistinguishable; `offline_access` is not explained.

## Recommended fix
1. Backend DTO: add `client_logo_url`, `client_uri`, `policy_uri`, `tos_uri`, `redirect_host`, `audience` (API name), `scopes: [{name, description, sensitive}]`, `user: {display_name, email}`.
2. SPA: header with client logo + name + host; signed-in-as row with "Not you? Sign out"; scope list with descriptions, `offline_access` worded as "stay signed in"; legal links; Allow / Deny with Deny as the visually equal secondary.
3. Errors inline; an expired challenge offers "Return to {App}" (continue with `access_denied`).
4. Same scope descriptions on the connected-apps page (`/oauth/grants`).

## Acceptance criteria
- [ ] Consent shows client identity, redirect host, account and described scopes.
- [ ] A failed submit shows an inline error and cannot be re-submitted on a spent challenge.

## Tests to add
- `OAuthConsentPage` render and error tests; backend DTO test.

## Related
OAU-027, `23c11e90`, `d6a8b21e`, UIX-108, UIX-111.

## Fix 2026-12-03
Changes (SPA `pages/oauth/consent/OAuthConsentPage.tsx`, existing design kept):
- Shows where the user is sent back ("You will be returned to {redirect host}", from the server's `redirect_uri`), the signed-in account ("Signed in as … · Not you?" which signs out and returns to sign-in), and the permissions through the shared `RequestedAccess` list: standard scopes in words (`offline_access` = "Stay signed in and access your account while you are away"), API scopes by name.
- A failed submit is an inline `role="alert"` (no toast); the single-use challenge cannot be resubmitted (Allow/Deny disabled) and the alert offers "Return to {host}".
- Connected apps (`/oauth/grants`) use the same scope descriptions (`lib/scopes.ts`), raw name in the tooltip.
Left open: `client_logo_url`, `client_uri`, `policy_uri`, `tos_uri` are not in the client model; adding them is a client-registration change (console + DCR) outside this ticket. Audience (API) name is not in the consent DTO.
Tests: `pages/oauth/consent/OAuthConsentPage.test.tsx` (client, destination host, account, described scopes; failed submit inline, buttons disabled, return link).

## Fix 2026-12-04
No code change. The consent page already renders every field the backend sends (`client_logo_url`, `client_uri`, `policy_uri`, `tos_uri` in `OAuthConsentPage.tsx`; `OAuthConsentChallengeResponseDTO` in `internal/oauth/types.go`). The remainder is backend: add the requested audience/resource display name to `OAuthConsentChallengeResponseDTO`, and store the DCR-registered `logo_uri`/`policy_uri`/`tos_uri` so DCR clients have them; the SPA then needs one more row.

**Tests:** none (no change).

**DB:** none

## Fix 2026-12-05
(a) `OAuthConsentChallengeResponseDTO` gains `audience` (the RFC 8707 identifier the challenge carries, already verified against `client_apis`) and `audience_name` (the API's `display_name`, else `name`, looked up in the challenge's tenant). The identity consent page reads "This will allow {client} to use {API name} and to:" with the identifier as the tooltip.
(b) DCR: `logo_uri`, `policy_uri`, `tos_uri` are validated in `OAuthClientRegistrationRequestDTO.Validate` (https, ≤ 2048 chars, host present, no userinfo), stored in new `clients` columns (edited in place in `019_create_clients_table.go`; oauth `Client` projection writable, client-domain model read-only), echoed by `POST /oauth/register` and `GET /oauth/register/{client_id}`, returned on the client REST response and the gRPC `Client` message (`logo_uri`/`policy_uri`/`tos_uri`, fields 17-19, `client.pb.go` regenerated), and used on the consent screen where the client has no branding of its own (branding still wins). Identity consent already renders logo (img with alt, no-referrer) and https-only links with `rel="noopener noreferrer"`; the console client details DCR card ("Registration metadata") now shows the logo and the privacy/terms links (https only, `rel="noopener noreferrer"`). OpenAPI updated. No route or guard changed.

**Tests:** Go `TestOAuthAuthorizeService_GetConsentChallenge/DCR_metadata_and_the_API_display_name`, `TestOAuthClientRegistrationRequestDTO_Validate` (http, script scheme, userinfo, relative, too long), `TestOAuthRegisterService_Register/logo_uri,_policy_uri_and_tos_uri_are_stored_and_echoed_(UIX-109)`, `TestOAuthRegisterService_Read_ReturnsDisplayLinks`, `TestClientResponse_DCRDisplayLinks` (REST + gRPC); unit `./internal/oauth`, `./internal/client`, `./internal/server`; real DB `-tags integration -run 'TestDynamicClientRegistration_PersistsOnPostgres' ./tests/integration/` (stored, read back, userinfo refused 400); vitest identity `OAuthConsentPage.test.tsx`, console `ClientInformation.test.tsx`.

**DB:** `ALTER TABLE clients ADD COLUMN IF NOT EXISTS logo_uri VARCHAR(2048), ADD COLUMN IF NOT EXISTS policy_uri VARCHAR(2048), ADD COLUMN IF NOT EXISTS tos_uri VARCHAR(2048);`
