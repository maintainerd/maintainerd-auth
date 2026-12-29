# Integrating an external app

How to sign users in to an app on **another domain**, and how to protect its API with maintainerd-auth tokens. Use any standard OIDC/OAuth 2.0 library, or the maintainerd SDKs.

The example deployment:

| Setting | Example | Role |
|---|---|---|
| `APP_PUBLIC_HOSTNAME` | `https://identity-api.auth.example.com` | **The OIDC issuer.** Discovery, token, JWKS, userinfo, revoke, introspect (port 8081) |
| `APP_FRONTEND_IDENTITY_HOSTNAME` | `https://identity.auth.example.com` | Hosted login for the **system** tenant |
| tenant `acme` | `https://acme.identity.auth.example.com` | Hosted login for tenant `acme` (needs wildcard DNS and TLS) |
| your app | `https://app.other.example` | The relying party |

Ports 8080 (control plane) and 8082 (metrics, probes) are never part of an integration. Keep them private.

**Step-by-step guides by app type**, each with console steps, the values to copy, a library snippet and a troubleshooting table:

| App type | Guide | Library in the snippet |
|---|---|---|
| Single-page app | [integration/spa.md](integration/spa.md) | oidc-client-ts |
| Server-side web app | [integration/web-app.md](integration/web-app.md) | openid-client (Node) |
| API / resource server | [integration/api.md](integration/api.md) | jose (Node), maintainerd-sdk (Go) |
| Machine-to-machine | [integration/m2m.md](integration/m2m.md) | curl, maintainerd SDKs |
| Native / mobile | [integration/native.md](integration/native.md) | AppAuth |
| maintainerd core (control plane) | [integration/core.md](integration/core.md) | gRPC, maintainerd SDKs |

This page is the reference they share.

## 1. Register the app

In the console, under the tenant your users belong to, create a **client**:

| App type | Client type | Token endpoint auth |
|---|---|---|
| SPA (browser) | `spa` | `none` (public, PKCE) |
| Server-side web app | `traditional` | `client_secret_basic`, `client_secret_post`, `private_key_jwt` or `client_secret_jwt` |
| Native / mobile | `mobile` | `none` (public, PKCE) |
| Service or API (machine-to-machine) | `m2m` | a secret or `private_key_jwt`; never `none` |

- Add every **redirect URI** exactly. Matching is exact; loopback redirects (`http://127.0.0.1:<any port>/…`) follow RFC 8252.
- **CORS follows the redirect URIs.** The origin of each redirect URI on an active, non-m2m client may call the public API from a browser. Add a **CORS Origin** only for an origin that has no redirect URI. The console's former "Allowed Origins" / login URI fields are gone.
- Copy the `client_id` (and the secret, shown once).

## 2. Discovery and the issuer

```
GET https://identity-api.auth.example.com/.well-known/openid-configuration
```

Configure your library with the **issuer** `APP_PUBLIC_HOSTNAME` (scheme, no trailing slash). Not the login UI host: every token's `iss` is the issuer, and libraries check that discovery's `issuer` equals what you configured.

Discovery advertises:
- `authorization_endpoint` and `end_session_endpoint` on the hosted login (`https://identity.auth.example.com/oauth/authorize`, `/oauth/end_session`). A browser navigates there.
- `token_endpoint`, `userinfo_endpoint`, `jwks_uri`, `revocation_endpoint`, `introspection_endpoint`, `pushed_authorization_request_endpoint` on the issuer, under `/api/v1/oauth/…`.
- `code` flow only, `S256` PKCE only, `RS256`/`PS256` ID tokens, DPoP algorithms.

**Non-system tenants:** discovery always names the system tenant's login host. When a client of tenant `acme` sends the browser there, auth forwards it to `https://acme.identity.auth.example.com/oauth/authorize` with the same query (only when the `redirect_uri` is registered for that client). Silent (`prompt=none`) and PAR requests cannot be forwarded and fail with `client_id is not registered for the tenant of this login host`. For such clients, override the authorization and end-session endpoints in your library with the tenant's login host. The issuer and every other endpoint stay the same.

## 3. Sign a user in

Authorization code flow with PKCE:

```
https://identity.auth.example.com/oauth/authorize
  ?response_type=code&client_id=…&redirect_uri=…
  &scope=openid%20profile%20email%20offline_access
  &code_challenge=…&code_challenge_method=S256&state=…&nonce=…
  &audience=urn:maintainerd:api:3k9x…   (optional, see step 4)
```

- PKCE is required for public clients, and for every client while the tenant's `require_pkce` policy is on (the default).
- Scopes: `openid`, `profile`, `email`, `offline_access`. A refresh token is issued only with `offline_access`.
- Exchange the code at `token_endpoint`. Public clients send `client_id` and `code_verifier`; confidential clients authenticate as registered.
- **Refresh tokens rotate.** Send each refresh once and keep the new one. A second use within the reuse window (10 s by default) gets `invalid_grant`; a later reuse revokes the whole token family and signs the user out. Do not refresh concurrently from several tabs.
- Profile claims use the OIDC Core §5.1 names in both the ID token and `/userinfo`, released per scope (§5.4): `profile` → `name`, `given_name`, `family_name`, `middle_name`, `preferred_username`, `picture`, `birthdate`, `gender`, `zoneinfo`, `locale`, `updated_at` (seconds since the epoch); `email` → `email`, `email_verified`; `phone` → `phone_number`, `phone_number_verified`; `address` → `address` (an object with `formatted`, `street_address`, `locality`, `region`, `postal_code`, `country`). Discovery's `claims_supported` lists exactly these plus the protocol claims.
- Log out by sending the browser to `end_session_endpoint` with `id_token_hint` and `post_logout_redirect_uri`. No access token is needed. Back-channel logout (a signed logout token posted to the client's registered URI) is also supported.

## 4. Tokens for your API (`audience`)

Without an audience, an access token's `aud` is your `client_id`. That token is only good for your app and userinfo. To call **your API**:

1. In the console, create a service and an **API** under it. Its **identifier** is an absolute `https://` URI you choose, or a generated `urn:maintainerd:api:…`. Identifiers are unique across all tenants.
2. Add the API's permissions, and grant them to users through roles.
3. **Link the client to the API** (client → APIs). A client can only ask for APIs it is linked to.
4. Send `audience=<identifier>` on the authorize request (or the `client_credentials` request). `resource=<identifier>` (RFC 8707) works too, since every identifier is an absolute URI. Sending both with different values fails. (The seeded API and APIs created before identifiers became URIs keep an `api-…` identifier, which only `audience` can name.)

5. If the client asks for consent (**Require consent**, on by default), also request the permissions as **scopes**, e.g. `scope=openid orders:read`, and add them to the client's allowed scopes. Such a client gets only the permissions the user consented to. A client that asks for no consent gets all of the user's permissions for the API.

The token then has `aud` = the API identifier and a `permissions` array with the user's permissions **for that API**. An audience the client is not linked to fails with `invalid_target`.

The audience is stored with the refresh token. A refresh **keeps the same audience** when it names none, re-checks the client → API link, and refuses a different audience (`invalid_target`). Refreshing also keeps the user's login session alive; once the session has ended, refresh returns `invalid_grant`.

Machine-to-machine: `grant_type=client_credentials&audience=<identifier>`. Permissions come from the client's roles and direct permissions. The `scope` parameter is not used for authorization, and the token's `scope` is empty.

## 5. Verify tokens in your API

Access tokens are JWTs. Check all of these:

| Check | Value |
|---|---|
| Signature | keys from `jwks_uri`, chosen by `kid`. Accept **RS256 and PS256** only (the algorithm is a per-tenant setting; JWKS keys carry no `alg`) |
| Header `typ` | `at+jwt` (RFC 9068). This keeps ID and refresh tokens out |
| `iss` | exactly the issuer |
| `aud` | your API identifier. **Required**. API identifiers are unique across all tenants, so no other tenant can hold yours |
| `tenant_id` | the UUID of the tenant that owns your API. **Required**: every tenant's tokens share one issuer and one key set, so `aud` and `tenant_id` together are what isolate you. Never accept a token whose `tenant_id` is not your tenant |
| `exp`, `nbf` | with a small leeway (about 30 s) |
| `token_type` claim | `access_token`, or `DPoP` for a DPoP-bound token (see step 7) |

Authorize on the `permissions` array. `tenant_id` holds the tenant's UUID, `sub` the user (for M2M, the client's service name or `client_id`), `client_id` the calling app, `sid` the login session, `acr`/`amr`/`auth_time` how the user signed in. A service-bound M2M client's token also carries `svc` (the service name). These are the only tenant and authorization claims auth mints: there is no `tenant`, `tenant_slug` or `permissions_by_service` claim, and `scope` is not a permission list.

Cache JWKS and refetch on an unknown `kid`, at most every few seconds. Keys rotate; old keys stay published until retired.

## 6. Introspection and revocation

A JWT check cannot see revocation. To ask the server, call `introspection_endpoint` (RFC 7662):

```
POST https://identity-api.auth.example.com/api/v1/oauth/introspect
Authorization: Basic base64(client_id:client_secret)
Content-Type: application/x-www-form-urlencoded

token=<access token>
```

The caller must be a **confidential client** (public clients are refused) of the **same tenant** as the token's client; anything else gets `{"active": false}`. ID tokens are never active. A user's token stops being active at once when an administrator suspends, deactivates or deletes the account; an API that only checks the signature accepts it until it expires (15 minutes by default). Register an `m2m` client for your API to use here.

`revocation_endpoint` takes the same client authentication as the token endpoint.

## 7. DPoP (optional)

Send a `DPoP` proof header (RFC 9449) on the token request and the token is bound to your key: it carries `cnf.jkt` and `token_type: DPoP`. If the server answers `use_dpop_nonce`, retry with the `DPoP-Nonce` it returned. To bind the authorization code to the key as well, send its JWK thumbprint as `dpop_jkt` on the authorize request, or send a `DPoP` proof with the pushed request (PAR); the code is then redeemed only with a proof from that key. CORS allows the `DPoP` header and exposes `DPoP-Nonce` and `WWW-Authenticate`, so a browser app can use it.

An API that receives a DPoP-bound token must require `Authorization: DPoP <token>` with a valid proof whose key thumbprint equals `cnf.jkt`, and refuse the same token as `Bearer`.

## 8. SDKs

| SDK | Use |
|---|---|
| `@maintainerd/maintainerd-sdk-javascript` | `OAuthClient` (browser login, from `/browser`), `TokenVerifier` (Node), `clientCredentials` / `privateKeyJwt`, `introspect`, `revoke`, `discover` |
| `github.com/maintainerd/sdk` (Go, repo `maintainerd-sdk`) | `auth.Verifier` and HTTP middleware (iss, aud, `token_type`, RS256/PS256, 30 s leeway, DPoP), `ClientCredentials` / `PrivateKeyJWT` credentials, `auth.Discover` |

Configure both with the **issuer**, never the login UI host. Both verifiers require issuer and audience. Set the expected tenant (`Verifier.ExpectedTenant` in Go, `expectedTenant` in JS) to your tenant's UUID (step 5). The Go module path `github.com/maintainerd/sdk` does not yet match its repository, so `go get` does not resolve it outside the maintainerd workspace.

## Production edge

The full layout is in [Reference production topology](operations/reference-topology.md).

- Route `/.well-known/` and `/api/` on the issuer host to port 8081.
- The proxy must forward `Host`, `X-Forwarded-Proto` and `X-Forwarded-For`. Set `TRUSTED_PROXY_CIDRS` to the proxy's addresses (avoid `TRUST_ALL_PROXIES`).
- Serve `*.identity.<base>` with wildcard DNS and TLS if you have non-system tenants.

## Troubleshooting

| Error | Cause |
|---|---|
| Library says the issuer does not match | It was configured with the login UI host. Use `APP_PUBLIC_HOSTNAME` |
| `client_id is not registered for the tenant of this login host` | A silent (`prompt=none`) or PAR request went to another tenant's login host, or the `redirect_uri` is not registered. Use `{tenant}.identity.<base>` |
| Browser blocks the token call (CORS) | The page's origin is not the origin of a redirect URI or a CORS Origin of an active client |
| `invalid_target` | The client is not linked to that API, the API is inactive, `resource` is not an absolute URI, or a refresh named a different audience |
| API rejects the token after login | `aud` is the `client_id` because no `audience` was sent, or the API's verifier checks the wrong issuer |
| `invalid_grant` on refresh | The refresh token was already used (rotation), or the login session ended |
| `use_dpop_nonce` | Retry the token request with the returned `DPoP-Nonce` in the proof |
