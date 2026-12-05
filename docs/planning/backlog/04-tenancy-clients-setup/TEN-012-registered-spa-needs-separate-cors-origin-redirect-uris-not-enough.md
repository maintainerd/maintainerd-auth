# TEN-012: Registering a SPA's redirect URIs is not enough to make it work: its browser origin must also be added as a separate `cors_origin_uri`, or the token exchange is silently blocked

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/client/cors_origins.go`, `internal/client/service_client.go` (`CreateURI`/`UpdateURI`), `internal/setup/service_setup_provision.go` (`originsOf`), `web/console/src/pages/clients/**` |
| Standard | RFC 6749 §3.1.2 / OAuth 2.0 for Browser-Based Apps (draft-ietf-oauth-browser-based-apps) §6; Auth0 "Allowed Origins (CORS) — callback URLs allowed by default" |

## Summary
The owner expects that registering an app's redirect URIs (and domain) is enough for it to work from any domain, as with Auth0/Google/Cognito. For a public SPA it is not. The browser's cross-origin `POST /oauth/token` is allowed only if the app's origin is stored as a separate `cors_origin_uri` row. If an operator registers only redirect URIs, the whole authorize leg works, then the browser drops the token response; the server logs nothing and the app shows a generic failure. Auth's own orchestrator setup path already derives CORS origins from redirect URIs for exactly this reason. The ordinary client registry does not. The console also shows a second field, "Allowed Origins" (`origin_uri`), that nothing ever reads (TEN-022).

## Evidence
`internal/client/cors_origins.go:144-163` — the CORS allow-list reads only explicit `cors_origin_uri` rows:
```go
Model(&ClientURI{}).
Select("client_uris.uri AS uri").
...
Where("client_uris.type = ?", shared.ClientURITypeCORSOrigin).
```
`internal/setup/service_setup_provision.go:637-641` — the setup path derives them and explains why the general path should too:
```go
// Derived from the redirect URIs rather than taken as a parameter: a redirect
// URI is where this service sends the authorization code, so its origin is by
// definition the origin the app runs on and will exchange from. Asking the
// caller for the same fact twice invites the two to disagree.
corsOrigins := originsOf(redirects)
```
`internal/client/service_client.go:1523` / `:1630` — `CreateURI`/`UpdateURI` validate only `redirect_uri`/`logout_uri`/`login_uri`. A `cors_origin_uri` is accepted as any 5-200 char string (`validation_client.go:137-147`) and silently dropped at read time if it is not a valid origin (`cors_origins.go:189-205`).

`web/console/src/pages/clients/details/components/ClientUris.tsx:16-26` — for a SPA the console shows three similar fields: "Redirect URIs", "Allowed Origins" (`origin_uri`, never enforced) and "CORS Origins" (`cors_origin_uri`, the only one that matters).

## Impact / failure scenario
An operator registers `https://app.example.com/callback` for a SPA. The user signs in and is redirected back with a code. The SPA's `fetch('/oauth/token')` fails CORS; the server returns 200 but the browser hides it. If the operator fills "Allowed Origins" (the field named as Auth0 names it), nothing changes. This is the most common onboarding path for third-party SPAs, and the one the owner says must work out of the box.

## Root cause
Web origins are modelled as an independent, manually maintained list, instead of being derived from data the registry already holds (redirect URIs). Two near-identical URI types (`origin_uri`, `cors_origin_uri`) blur which one is real.

## Recommended fix
- In `CORSOriginResolver.refresh`, also include the origins of `redirect_uri` rows for public browser clients (`client_type = spa`), and optionally all interactive clients, normalized with the existing `normalizeOrigin`. Keep `cors_origin_uri` as an additive "extra origins" list (Auth0 model: callback URLs are allowed by default).
- Validate `cors_origin_uri` at write time: absolute `https` origin (or `http` loopback), no path/query/fragment, not `null`, no wildcard.
- Collapse the console to a single "Allowed web origins (in addition to redirect URI origins)" field. Drop `origin_uri` (TEN-022).
- Trade-off: deriving origins widens the non-credentialed CORS allow-list to every registered redirect origin. Risk is low because the registry is deployment-wide and bearer-only by design (`cors_origins.go:46-64`). Consider limiting derivation to `spa` clients if operators want tighter defaults.

## Acceptance criteria
- [ ] A SPA client registered with only `https://app.example.com/callback` can complete code + PKCE including the cross-origin token exchange from `https://app.example.com`.
- [ ] `cors_origin_uri` values that are not valid origins are rejected with 400 at write time.
- [ ] The console shows one origins field with copy saying redirect URI origins are included automatically.

## Tests to add
- `CORSOriginResolver` test: a `redirect_uri` on an active SPA client of an active tenant → origin allowed; on an inactive client or suspended tenant → not allowed.
- `CreateURI` validation tests for `cors_origin_uri` (path, wildcard, `null`, http non-loopback).

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [TOK-017](../01-tok-cross-domain/TOK-017-cors-requires-separate-origin-registration-and-spans-control-plane.md)
TEN-014 (`domain` semantics), TEN-022 (dead `origin_uri`/`login_uri`), TEN-024 (localhost redirect URIs), TEN-005 (CORS rows go stale on rename). JWT/CORS area: `CORSMiddleware` behaviour for registered origins.

## Re-audit 2026-11-28
Still valid. Two registration-side details to add (the resolver side is with the TOK CORS tickets):
- A `cors_origin_uri` saved with an explicit default port (`https://app.example.com:443`) is stored as-is and `normalizeOrigin` keeps the port (`internal/client/cors_origins.go:189-205`), so it never equals the browser's `Origin: https://app.example.com`. Write-time validation should strip default ports and store the normalized origin.
- The URI DTO caps every URI at 200 characters (`internal/client/validation_client.go:139-141`) while the column is `VARCHAR(2048)` (`internal/platform/database/migration/020_create_client_uris_table.go:15`); long redirect URIs are refused at the API for no schema reason.
- Setup's `EnsureConsoleClient` derives origins with `originsOf` (`internal/setup/service_setup_provision.go:689-705`), which also keeps an explicit default port. One shared normalizer for both paths keeps them uniform.

## Fix 2026-11-28
- `internal/client/cors_origins.go`: the allow-list now also contains the origin of every `redirect_uri` of an active, non-m2m client of an active tenant (read-time derivation, like setup's `originsOf`). `cors_origin_uri` is the "extra origins" list. Derivation is at read time rather than by materialising rows (TOK-017's idea), so deleting a redirect URI also removes its origin and nothing goes stale.
- `cors_origin_uri` is validated at write time (`ValidateRegisteredCORSOrigin`): absolute origin, no path/query/fragment/userinfo, no wildcard, not `null`, https or http on localhost/loopback.
- Default ports: one normalizer, `middleware.NormalizeOrigin` (used by the resolver and the env list), drops `:443`/`:80`, so a stored `https://app.example.com:443` matches. Values are stored as entered and normalized on read, which also covers rows setup already wrote.
- Console copy says redirect URI origins are included automatically.
- Preserved: non-credentialed CORS, active client/tenant filters, fail-closed behaviour, the miss-refresh.

Tests: `TestCORSOriginResolver_DerivesOriginsFromRedirectURIs`, `TestNormalizeOrigin/default_ports_are_dropped`, `TestValidateRegisteredCORSOrigin`, `TestClientService_URIWriteValidation`.
