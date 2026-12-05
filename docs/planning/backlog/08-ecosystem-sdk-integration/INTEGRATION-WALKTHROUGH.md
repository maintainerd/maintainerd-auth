# maintainerd-auth integration walkthrough: as-is vs. target

This walkthrough traces, from code and docs only, what a developer has to do today to integrate five kinds of apps with a **standalone** maintainerd-auth, using standard libraries. Each friction point links to its ticket. The last section describes the "Auth0-like" path once those tickets are fixed.

Example deployment (mirrors `maintainerd-dev` / `maintainerd-demo`):

| Setting | Value | Role |
|---|---|---|
| `APP_PUBLIC_HOSTNAME` | `https://identity-api.auth.example.com` | **OIDC issuer**: discovery, token, JWKS, userinfo, revoke (port 8081) |
| `APP_FRONTEND_IDENTITY_HOSTNAME` | `https://identity.auth.example.com` | Hosted login UI for the **system** tenant (port 3001) |
| tenant `acme` login | `https://acme.identity.auth.example.com` | Hosted login UI for tenant `acme` (wildcard DNS + TLS required) |
| `APP_PRIVATE_HOSTNAME` | `https://console-api.auth.example.com` | Control plane (port 8080). Must **not** be public (ECO-022) |
| App | `https://app.other-domain.com` | The relying party being integrated |

---

## Common prerequisites (all app types)

| Step | As-is behaviour | Friction / ticket |
|---|---|---|
| 1. Pick the issuer | Must be `APP_PUBLIC_HOSTNAME` with scheme, no trailing slash. The JS SDK docs say to use the identity UI host instead. | ECO-025 |
| 2. Know your tenant's login host | Not in discovery. The system tenant uses `identity.<base>`; tenant `acme` uses `acme.identity.<base>`. On the wrong host you get `invalid_request: unknown client_id`. | **ECO-002** |
| 3. Register the client in the console | `Domain` is **required**. It is unverified and decides first-party status (same registrable domain as the issuer = access to account APIs). Redirect URIs are exact-match (good). | (area 04) |
| 4. Register an API to get tokens for your backend | Create Service → API (identifier is **generated** `api-xxxxxxxxxxxx`) → permissions → link the client to the API → role → assign to users. | ECO-017 |
| 5. Production edge | Proxy must forward `Host`/`X-Forwarded-Proto`/`X-Forwarded-For`. Set `TRUSTED_PROXY_CIDRS` (not `TRUST_ALL_PROXIES`). Route `/.well-known/` **and** `/api/` on the issuer host. Wildcard DNS/TLS for `*.identity.<base>`. Keep 8080/8082 private. | ECO-022, ECO-026 |

---

## (a) SPA on `https://app.other-domain.com` (e.g. oidc-client-ts)

| # | Developer step | What actually happens | Ticket |
|---|---|---|---|
| a1 | Client type **SPA**, redirect `https://app.other-domain.com/callback` | OK | |
| a2 | Add the origin to **"Allowed Origins"** (the obvious field) | **Inert.** Only **"CORS Origins"** (`cors_origin_uri`) is read. The token exchange later fails with a browser CORS error and nothing in the server log. | **ECO-016** |
| a3 | `authority: https://identity-api.auth.example.com` | Discovery loads (CORS OK once the origin is in "CORS Origins") | |
| a4 | `signinRedirect()` | The browser goes to discovery's `authorization_endpoint` = `…/api/v1/oauth/authorize` and **renders a JSON `login_required` body**. Workaround: override `metadata.authorization_endpoint` to `https://{tenant-login-host}/authorize`. | **ECO-001**, **ECO-002** |
| a5 | Ask for an API token | Must send the non-standard `audience=api-xxxx`. RFC 8707 `resource=` is rejected (`invalid_target`) because the identifier is not a URI. | ECO-017 |
| a6 | Callback / code exchange (cross-origin POST) | Works if the request stays CORS-simple. Adding `DPoP` or `Cache-Control` fails preflight (core had to strip `Cache-Control`). | ECO-016 |
| a7 | Read the token | `aud` = API identifier (or client_id if no audience). Permissions are in the `permissions` array (only when an audience was requested), the tenant in `tenant_id`, and there is no `typ: at+jwt`. | ECO-008, ECO-009 |
| a8 | Profile from the ID token | `first_name`/`last_name`/`phone`, not `given_name`/`family_name`/`phone_number` | ECO-028 |
| a9 | Stay signed in: silent renew | `prompt=none` in an iframe answers with a private `postMessage`, so the library times out | ECO-021 |
| a10 | Stay signed in: refresh token | Requires `offline_access`. Rotation is on, and concurrent refresh hits the reuse window (the JS SDK logs the user out) | ECO-013 |
| a11 | Token storage | JS SDK default is `sessionStorage` (XSS-readable). Its "cookie mode" does not work cross-domain and still returns tokens in the body. | ECO-030, ECO-014 |
| a12 | Logout | Discovery `end_session_endpoint` requires a bearer, so a navigation gets 401. Workaround: send the browser to `https://{tenant-login-host}/oauth/end-session`. The first-party consoles get this wrong too (`/end-session` → 404 page). | **ECO-001**, ECO-007 |
| — | Using **maintainerd-sdk-javascript** instead | The README's issuer (identity UI host) breaks discovery (dev: HTML; release: issuer mismatch). `login()` then follows the JSON authorize endpoint. | ECO-025, ECO-001 |

## (b) Server-side web app (confidential, e.g. openid-client / next-auth / Spring / ASP.NET)

| # | Step | As-is | Ticket |
|---|---|---|---|
| b1 | Client type **traditional**, `client_secret_basic`, exact redirect URI | OK. The console also offers `tls_client_auth` methods that the runtime refuses. | (area 04) |
| b2 | `issuer = https://identity-api…` | Discovery OK. Configuring the hosted-login host fails the library's issuer check. | ECO-025 |
| b3 | Login redirect | JSON authorize page, so `authorization_endpoint` must be overridden per tenant | **ECO-001**, **ECO-002** |
| b4 | Code exchange (server→server) | Works. `client_secret_basic`/`post`/`private_key_jwt` accepted. | |
| b5 | ID token validation | `iss` exact, `aud = client_id`, `nonce`, `at_hash`: all good | |
| b6 | User profile | Non-standard claim names | ECO-028 |
| b7 | Logout | Back-channel logout works (signed logout token). RP-initiated logout via discovery returns 401. | ECO-001 |

## (c) Backend API / resource server on another domain (e.g. Spring Resource Server, express-oauth2-jwt-bearer, go-oidc)

| # | Step | As-is | Ticket |
|---|---|---|---|
| c1 | Register the API, copy its identifier | Random `api-xxxx`. You cannot choose `https://api.other-domain.com`. | ECO-017 |
| c2 | Configure validation: JWKS `https://identity-api…/.well-known/jwks.json`, `iss` exact, RS256 | Works. `kid` present, and JWKS publishes DB + in-memory keys (good). | |
| c3 | **Audience check** | **Mandatory**: all tenants share one issuer and one key, so `aud` is the only isolation. The SDK verifiers make it optional. | **ECO-002**, **ECO-003** |
| c4 | Reject non-access tokens | Must check `token_type == "access_token"` (no `typ: at+jwt`). Otherwise ID and logout tokens pass when `aud = client_id`. | ECO-009 |
| c5 | Clock skew | Use leeway. The Go SDK has none, so fresh tokens are rejected when the RS clock lags. | ECO-011 |
| c6 | Authorization | Read `permissions` (role-derived), not `scope`. Core and the SDK merge both, which lets client config grant permissions. | ECO-008, ECO-019 |
| c7 | Tenant | `tenant_id` (UUID). The SDKs read `tenant`/`tenant_slug` (never minted). | ECO-008 |
| c8 | Revocation | Introspection is not reachable for an RS (internal port, user bearer). Rely on short TTLs. | ECO-015 |
| c9 | Using **maintainerd-sdk** (Go) | Not `go get`-able outside the workspace. `sdk.New` README example verifies without iss/aud. JWKS boot behaviour can 401 for minutes. | ECO-023, ECO-003, ECO-012 |
| c10 | Using **maintainerd-sdk-javascript** (Node) | `TokenVerifier` iss/aud/exp optional, and unthrottled JWKS refetch | ECO-003, ECO-029 |

## (d) Machine-to-machine service

| # | Step | As-is | Ticket |
|---|---|---|---|
| d1 | Client type **m2m** (`client_secret_basic` or `private_key_jwt` with JWKS) and link it to the target API. Grant permissions via client roles/permissions. | OK, but there is no client→API linking in the post-setup gRPC surface (ecosystem) | ECO-006 |
| d2 | `grant_type=client_credentials&audience=api-xxxx` | `resource=` cannot name the API. Without an audience, `aud = client_id`. | ECO-017 |
| d3 | `private_key_jwt` | `client_id` form field is **required** even with an assertion. Assertion `aud` must be the **public** issuer or `…/api/v1/oauth/token` (not an internal URL). Both SDKs omit `client_id`. | **ECO-004** |
| d4 | `scope=orders:write` | Silently ignored. The token has `scope: ""` and the response has no `scope`. Authorization is only in `permissions`. | ECO-018 |
| d5 | Go SDK gRPC client | Plaintext by default, and credential errors are swallowed | ECO-024 |

## (e) Native / mobile app (e.g. AppAuth)

| # | Step | As-is | Ticket |
|---|---|---|---|
| e1 | Client type **mobile**, custom-scheme or loopback redirect, PKCE | OK (loopback port exception per RFC 8252, good) | |
| e2 | AppAuth discovery → system browser to `authorization_endpoint` | JSON page, so the tenant login host must be hard-coded | **ECO-001**, **ECO-002** |
| e3 | Code exchange / refresh | Works natively (no CORS). `offline_access` is needed for refresh. | |
| e4 | Logout | End-session via discovery returns 401 | ECO-001 |

## Ecosystem ("controlled") mode, as integrated by core

| Seam | As-is | Ticket |
|---|---|---|
| Core verifying auth tokens | iss + aud + JWKS via the SDK (good). Zero leeway, JWKS boot window, plaintext JWKS allowed, scope treated as permission, ID tokens accepted. | ECO-011, ECO-012, ECO-010, ECO-019, ECO-009 |
| Agent → core | Cannot authenticate outside development (no `client_id`, no audience, no `core:agent:gateway` grant) | **ECO-005** |
| Steward after setup lock | APIs get random identifiers, no client→API grants, drift reported as "ensured" | **ECO-006** |
| Consoles | Hand-built identity URLs. Logout goes to a 404 page, and the Secret console's config sends `/authorize` to the API host. | ECO-007 |
| Tenant lifecycle | Contract says core owns it; neither side implements that | ECO-020 |
| Duplicate enforcement code | Three private copies in core instead of the SDK | ECO-031 |

---

## Target "Auth0-like" path (after the fixes)

Updated 2026-12-02 against the code (HEAD `825d48dc`). The published guide is `maintainerd-auth/docs/integration.md` (ECO-026). ✅ = true in the code now, ⬜ = still open.

**Any app type**
1. ✅ Create the client and add the callback URL. The browser origin is derived from the redirect URIs; `cors_origin_uri` is the only extra origin field, and `origin_uri` / `login_uri` writes are refused (ECO-016 → TEN-022, TEN-012).
2. ✅ Configure the library with `issuer = APP_PUBLIC_HOSTNAME` and `client_id`. Discovery's `authorization_endpoint` / `end_session_endpoint` now point at the hosted login pages (`/oauth/authorize`, `/oauth/end_session`), and end-session needs no bearer (ECO-001 → OAU-002, OAU-007).
   ⬜ Discovery still names only the **system** tenant's login host; a non-system tenant's client must override it with `{tenant}.identity.<base>` (ECO-002).
3. 🟨 For your API: link the client to the API and send `audience=<identifier>`; the token gets `aud` = the API and a `permissions` array for that API. ⬜ REST-created identifiers are still generated `api-…`, so RFC 8707 `resource=` (absolute URI) cannot name them (ECO-017).
4. ✅ Published integration guide (ECO-026). ⬜ Claim contract still uses `first_name` / `last_name` / `phone` (ECO-028).

**(a) SPA:** ✅ `oidc-client-ts` with `{ authority: issuer, client_id, redirect_uri, scope: 'openid profile email offline_access', extraQueryParams: { audience } }`; the token call passes CORS from the redirect URI; DPoP works through CORS (`DPoP` allowed, `DPoP-Nonce` / `WWW-Authenticate` exposed). ✅ The API audience survives refresh, and refresh keeps the login session alive (OAU-011, TOK-020). ⬜ Silent renew via `prompt=none` iframe (ECO-021 → OAU-013), concurrent-refresh single-flight in the JS SDK (ECO-013), tokens in memory by default (ECO-030).

**(b) Server-side app:** ✅ `openid-client` / next-auth / Spring with `issuer`; RP-initiated logout via discovery and back-channel logout both work. ⬜ Standard profile claim names (ECO-028).

**(c) Resource server:** ✅ Access tokens carry `typ: at+jwt` and `token_type`; validate `iss`, `aud`, `typ`, `exp`/`nbf` with leeway; authorize on `permissions`. ✅ The SDK verifiers require iss/aud, accept RS256/PS256, refuse non-access and DPoP-as-Bearer tokens, and have a 30 s leeway (ECO-003, ECO-009 partial, ECO-011, ECO-033). ✅ Introspection is on the public issuer with client authentication, same-tenant callers only (ECO-015 / TOK-007). ⬜ Go SDK not `go get`-able outside the workspace (ECO-023); JS JWKS refetch throttling (ECO-029).

**(d) M2M:** ✅ `client_credentials` with `client_secret_basic` or `private_key_jwt` and `audience=<api>`; permissions from client roles. ⬜ `scope` is still ignored and the token's `scope` is empty (ECO-018 → OAU-023); `resource=` limited as in step 3.

**(e) Native:** ✅ AppAuth with `issuer`, a custom-scheme or loopback redirect, PKCE, refresh tokens, and end-session via discovery (system-tenant clients; others per ECO-002).

**Ecosystem:** unchanged by this update — ECO-005, ECO-006, ECO-010, ECO-020 (→ TEN-017), ECO-027, ECO-031 remain open.

---

## Re-audit 2026-11-28

The as-is path above was checked again against the code (HEAD `17aecdbc` plus in-flight files). Every row still holds. Corrections and additions:

| Row | Change | Ticket |
|---|---|---|
| a11 / c4 / c10 | Resource servers also accept **refresh tokens** as bearers through the SDK verifiers. A refresh token has `aud = client_id` and is never checked by `token_type`. Refresh tokens live much longer than ID tokens. | ECO-009 (re-audit section) |
| new c11 | A **DPoP-bound** token (`cnf.jkt`) is accepted as a plain `Bearer` by both SDK verifiers. The Go `auth.Verifier.Middleware` and `authz.Guard` reject the correct `DPoP` scheme. | **ECO-033** |
| new c12 | Go SDK 401/403 responses carry no `WWW-Authenticate`, so clients cannot tell an expired token from a wrong one. | ECO-034 |
| c2 | "RS256" works only while the tenant's signing algorithm is RS256. With PS256, the Go verifier (`auth/verifier.go:49`) and the JS verifier (`src/verify.ts:40`, RS256 only) reject every token. TOK-011 lists only the Go SDK; the JS SDK is affected too. | TOK-011 |
| a10 | The ID token returned by a refresh is stored and shown without verification. | ECO-035 |
| c5 | Zero leeway in the Go verifier is now Confirmed in the library source (golang-jwt v5.3.1 `validator.go:217-227`). | ECO-011 |

**Owner's "external host → invalid token", in order of likelihood:**
1. The app cannot use discovery's `authorization_endpoint` / `end_session_endpoint` (ECO-001 → OAU-002). Apps that get past this have hand-coded the identity UI host.
2. The `issuer` the app or its API is configured with is the identity UI host (the JS SDK docs say so), not `APP_PUBLIC_HOSTNAME`. Every `iss` check then fails (ECO-025).
3. The app is in a non-system tenant but uses the bare identity host (ECO-002).
4. The resource server's verifier rejects for reasons that do not show up on same-host apps: PS256 tenant (TOK-011), clock lag with zero leeway (ECO-011), JWKS boot window (ECO-012), a DPoP-bound token sent under the `DPoP` scheme (ECO-033). Same-host first-party apps use cookie sessions against auth's own middleware, which checks none of these the same way. That is why only they "work".

Checked again and still true: the issuer is uniform (`jwt/issuer.go:24`, used by every mint path), and the JWKS publishes DB plus in-memory keys. When `JWT_PRIVATE_KEY` is set, no in-memory rotation runs (`cmd/server/workers.go:52-69`), so env-key deployments do not lose their signing key on restart.
