# ECO-025: The JS SDK tells integrators to use the hosted identity UI host as the OIDC `issuer`, and skips the discovery issuer check that would have caught it

| Field | Value |
|---|---|
| Status | 🟨 Partial — SDKs and docs done; the maintainerd-dev nginx route is open (that repo had uncommitted changes and was skipped) |
| Type | Bug · Docs |
| Severity | Medium |
| Confidence | Confirmed (traced in code and config) |
| Mode | Both |
| Component | maintainerd-sdk-javascript `src/discovery.ts`, `src/oauth.ts`, `README.md`, `docs/browser-auth.md`; maintainerd-auth `internal/webui/assets_embed.go`; maintainerd-dev `nginx/local.conf` |
| Standard | OIDC Discovery 1.0 §4.3 (the returned `issuer` MUST be identical to the URL used to fetch the document) |

## Summary
Every JS SDK example configures `issuer: 'https://identity.auth.maintainerd.local'`, the hosted login UI. The token issuer is `APP_PUBLIC_HOSTNAME` (`https://identity-api.auth.maintainerd.local`). Results by topology:
- **Dev (nginx):** the identity host routes only `/api/` to auth and everything else to the SPA, so `discover()` gets `index.html` and throws a JSON parse error.
- **Release image:** the identity host proxies `/.well-known/` to the API, so discovery "works" but returns `issuer: https://identity-api…`. The SDK never compares it with the configured value, then follows `authorization_endpoint` to the JSON API (ECO-001).
- **Standard libraries** (oidc-client-ts, openid-client, go-oidc) given the documented host fail immediately with "issuer mismatch".
None of these failures points the developer to the actual problem.

## Evidence
`maintainerd-sdk-javascript/README.md:47,68` and `docs/browser-auth.md:36`: `issuer: 'https://identity.auth.maintainerd.local'` and `discover('https://identity.auth.maintainerd.local')`.

`maintainerd-sdk-javascript/src/discovery.ts:14-20`. There is no `issuer` equality check:
```ts
const url = issuer.replace(/\/+$/, '') + '/.well-known/openid-configuration'
const res = await fetchFn(url, { headers: { Accept: 'application/json' } })
if (!res.ok) throw new Error(...)
return (await res.json()) as OidcProvider
```
`maintainerd-sdk-javascript/src/oauth.ts:283`: the ID token `issuer` is taken from the discovered document, not from config.

`maintainerd-dev/nginx/local.conf:290-320`. The identity host has `location /api/` (auth) and `location /` (vite SPA). There is no `/.well-known/`.

`maintainerd-auth/internal/webui/assets_embed.go:37-43`. The release identity listener mounts `/.well-known/` → the data plane, whose discovery returns `issuer = config.AppPublicHostname` (`handler_discovery.go:29`).

`maintainerd-dev/README.md:259-263`: "The console's `VITE_OAUTH_ISSUER_URL` is `https://identity.auth.maintainerd.local`, which is **not** the service's `AUTH_ISSUER` … Same authorization server, two hostnames."

## Impact / failure scenario
A developer copies the README and gets either "Unexpected token '<'" or a redirect to a JSON error page. Switching to the correct issuer (`identity-api`) fixes discovery but still lands on JSON at `/authorize` (ECO-001). Two stacked misconfigurations, each with an unhelpful error.

## Root cause
The SDK conflates "where users log in" with "who issues tokens", mirroring the two-hostname split, and it lacks the §4.3 safety check.

## Recommended fix
- Docs: `issuer` = `APP_PUBLIC_HOSTNAME` (the API host). Explain the hosted login host separately until ECO-001 lands.
- `discover()`: throw `issuer mismatch: configured X, discovery says Y` when they differ after trailing-slash normalisation. Also verify `Content-Type: application/json` and give a targeted error ("this looks like the hosted login app, not the issuer").
- Cache discovery per issuer.

## Acceptance criteria
- [ ] Configuring the identity UI host yields a clear error naming the correct issuer.
- [ ] All docs and examples use the API host as the issuer.

## Tests to add
- `discovery.test.ts`: mismatched issuer throws; HTML response throws a targeted error.

## Related
ECO-001, ECO-002, ECO-007.

## Re-audit 2026-11-28
Re-confirmed from code: `docs/getting-started.md` (the "What you need" table), `docs/browser-auth.md:36` and `docs/configuration.md` still use `https://identity.auth.maintainerd.local`, and `maintainerd-dev/nginx/local.conf:290-320` still sends that host's `/.well-known/` to the Vite SPA. The Go SDK has the same missing check: `maintainerd-sdk/auth/discovery.go:29-53` also never compares `doc.issuer` with the requested issuer.

This is one of the most direct paths to the owner's "external apps get invalid token" complaint. A developer who follows the docs and passes that `issuer` to `TokenVerifier` gets `issuer mismatch` on every token. Consider High at triage. The fix stays the same, and it keeps every config that already points at `APP_PUBLIC_HOSTNAME` working.

## Fix 2026-11-28
- JS `src/discovery.ts`: throws `issuer mismatch: configured X, discovery says Y` (OIDC Discovery §4.3) and gives a targeted "looks like the hosted login app, not the issuer" error when the body is not JSON.
- JS docs (`README.md`, `docs/browser-auth.md`, `docs/getting-started.md`): issuer = `https://identity-api.auth.maintainerd.local` (auth's `APP_PUBLIC_HOSTNAME`).
- Tests: `discovery.test.ts` `throws an issuer mismatch naming the real issuer`, `throws a targeted error when the issuer URL serves HTML (the login app)`. Both failed before the fix.
- Left open: the same check in Go `auth/discovery.go`, and the nginx `/.well-known/` route in maintainerd-dev.

## Fix 2026-12-02
- Go `auth/discovery.go`: `Discover` returns `issuer mismatch: configured X, discovery says Y` when the document's `issuer` differs from the requested one (trailing slash ignored), and a "looks like the hosted login app, not the issuer" error when the body is HTML.
- Test: `auth` `TestDiscover` (new `discovery_test.go`); it failed before the fix.
- Left open: the nginx `/.well-known/` route in maintainerd-dev (outside the SDK repos).

## Fix 2026-12-03
- maintainerd-dev was not touched: its tree had uncommitted changes (`README.md`, `docker-compose.yml`, `scripts/dev.sh` → `dev.sh`).
- **Change to make there** (`nginx/local.conf`, the identity host server block, around `:290-320` at HEAD 99f3d31): add the same `location /.well-known/ { set $auth_data http://maintainerd-auth:8081; proxy_pass $auth_data; proxy_set_header Host $host; … }` block the `identity-api` server already has (`:84-96`). Dev then matches the release image (`internal/webui/assets_embed.go:37-43`). An SDK configured with the login host then gets `issuer mismatch: configured https://identity…, discovery says https://identity-api…`, which names the right issuer (acceptance 1), instead of the generic "looks like the hosted login app" error.
- Checked: no doc in either SDK names the login host as the issuer (acceptance 2).
