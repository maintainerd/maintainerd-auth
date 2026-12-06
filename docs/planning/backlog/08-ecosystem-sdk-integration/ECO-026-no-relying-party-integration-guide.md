# ECO-026: There is no relying-party integration guide; the facts an app developer needs are scattered across code comments, the dev README, and core's source

| Field | Value |
|---|---|
| Status | 🟨 Partial — SDK guides and README snippets run in CI against a live auth; the library snippets in this repository's `docs/integration/*.md` are not executed yet |
| Type | Docs |
| Severity | Medium |
| Confidence | Confirmed (docs tree reviewed) |
| Mode | Both |
| Component | maintainerd-auth `README.md`, `docs/` (features, overview, operations), `examples/quickstart/README.md` |
| Standard | — |

## Summary
Auth0, Cognito, and Keycloak each lead with "Register an application → configure your SDK/library with these values" guides per app type. maintainerd-auth's docs describe internals (feature maps with `file:line`, an operator runbook, contributor docs) but no page answers the integrator's questions:
- Which URL is the issuer?
- Where do users log in, and how does that differ per tenant?
- Which client fields must be set (`Domain`, redirect URIs, *CORS Origins* vs *Allowed Origins*)?
- How do I get a token for my API (register an API, link it to the client, send `audience`)?
- Where are permissions in the token (`permissions`, not `scope`)?
- What must an RS validate?
- Which proxy headers and trusted-proxy settings matter in production?
The quickstart ends at the setup wizard. The two-hostname rule is explained only in `maintainerd-dev/README.md` and in core's source comments.

## Evidence
- `maintainerd-auth/README.md` "Documentation" table: Features, Overview, Env vars, Runbook, Architecture, OpenAPI, Contributing. There is no "Integrate your app" entry. Port table at `README.md:79-85`.
- `maintainerd-auth/examples/quickstart/README.md`: the last step is "Open the setup wizard". It lists the OIDC discovery URL but not how to use it.
- `maintainerd-auth/docs/features/clients.md` (headings: Overview, How it works, Implementation, Configuration, Security) is an implementation reference. It does not say which URI type enables CORS (ECO-016) and states the opposite of current CORS behaviour (`:169`).
- The two-hostname rule lives only in `maintainerd-dev/README.md:259-263` and `maintainerd/internal/server/capabilities.go:127-139`.
- The tenant login host rule (`{tenant}.identity.<base>`) is described only for operators (`maintainerd-dev/README.md` "URL scheme", `docs/features/multi-tenancy.md:28`), not for app developers.

## Impact / failure scenario
Every integrator rediscovers ECO-001/002/016/017/018 by trial and error and reports "invalid token / invalid request" (the owner's experience). Support load and abandonment follow.

## Root cause
The docs were written from the implementer's perspective. No external integration was walked end-to-end as a documentation exercise.

## Recommended fix
Add `docs/integration/` with one page per app type (SPA, server-side web app, API/resource server, M2M, native/mobile), each giving: console steps, the exact values to copy, a working snippet for one mainstream library (oidc-client-ts, openid-client/next-auth, Spring/ASP.NET, go-oidc, AppAuth), the token claim contract, and a troubleshooting table that maps each error string to its cause. Link it first in the README and the quickstart. Keep it honest about current gaps until ECO-001/002 are fixed. `INTEGRATION-WALKTHROUGH.md` in this ticket folder is a starting draft.

## Acceptance criteria
- [ ] A new developer can integrate each of the five app types using only the guide and a standard library.
- [ ] The guide is exercised by an e2e test (see ECO-027) so it cannot rot.

## Tests to add
- Doc-snippet tests (or the e2e suite) running the guide's library configurations against the compose stack.

## Related
ECO-001, ECO-002, ECO-016, ECO-017, ECO-018, ECO-027, ECO-032.

## Fix 2026-11-28
- New `maintainerd-auth/docs/integration.md` ("Integrating an external app"), written against HEAD `825d48dc`: app type → client type / auth method table; redirect URIs (CORS now follows them, `cors_origin_uri` only for extra origins); issuer = `APP_PUBLIC_HOSTNAME` and what discovery advertises (hosted-login `/oauth/authorize` and `/oauth/end_session`); the per-tenant login host override still needed (ECO-002) and its exact error string; code + PKCE, `offline_access`, refresh rotation and the reuse window; `audience` (client → API link, `permissions` claim, `resource=` URI rule, persistence across refresh, `invalid_target`); JWT checks (RS256/PS256, `typ: at+jwt`, iss, aud, exp/nbf leeway, `token_type`); introspection (confidential, same-tenant caller) and revocation; DPoP (nonce, CORS headers, RS rule); the two SDKs; production edge; troubleshooting table.
- Linked from `README.md` (Documentation table, first after Features) and from `examples/quickstart/README.md`.
- `INTEGRATION-WALKTHROUGH.md` "Target" section rewritten as a ✅/⬜ status against the current code.
- Left open: per-app-type pages with library snippets and the doc-snippet/e2e test (ECO-027). Non-standard claim names (ECO-028), generated API identifiers (ECO-017) and the system-only discovery login host (ECO-002) are documented as current behaviour.
- Tests: none (docs only).

## Fix 2026-12-03
auth-docs clone `/tmp/claude-1000/-home-reyco-xreyc-maintainerd/1d626efa-83f8-441b-864d-bd85c2505d13/scratchpad/auth-docs`, branch `docs/eco-integration-guides`, commit 6c347b74:
- `docs/integration/spa.md` (oidc-client-ts), `web-app.md` (openid-client v6), `api.md` (jose and the Go SDK), `m2m.md` (curl and both SDKs), `native.md` (AppAuth-iOS). Each covers console steps, values to copy, a snippet, token facts, and a troubleshooting table. Each fact was checked against auth main: JWKS at `/.well-known/jwks.json`, token at `/api/v1/oauth/token`, Logout URI client type, custom-scheme and loopback redirects, the `unauthorized_client` condition, userinfo names.
- `docs/integration.md` links the five guides and was updated to auth main. API identifiers are `urn:maintainerd:api:…` or a chosen `https` URI, unique across tenants, so `resource=` works. The system login host forwards a tenant client's request (ECO-002). Userinfo uses OIDC names, while the ID token still does not (ECO-028). The SDKs have an expected-tenant option. The Go module path limit is stated (ECO-023).
- Not run: the library snippets were checked against each library's documented API, not executed.
- Left open: the doc-snippet / e2e test (acceptance 2). The SDK contract tests (ECO-027) are the base for it.

## Fix 2026-12-06
- The SDK-side docs are now exercised: the JS SDK's `docs/` snippets and the Go SDK README's `<!-- snippet: ... -->` blocks run against a seeded live auth in each SDK's contract CI (ECO-027), and a drift test fails when a README snippet and its test copy diverge.
- Left open: the five guides in this repository (`docs/integration/spa.md`, `web-app.md`, `api.md`, `m2m.md`, `native.md`) use third-party libraries (oidc-client-ts, openid-client, jose, AppAuth-iOS) whose snippets are still only checked against each library's documented API. Executing them belongs to the QA wave's protocol area (`docs/qa/`).
