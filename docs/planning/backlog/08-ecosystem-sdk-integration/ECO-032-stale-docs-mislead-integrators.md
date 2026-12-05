# ECO-032: Stale docs and comments describe an architecture that no longer exists (single-tenant instance, CORS "planned", separate frontend repos, discovery under `/api/v1`, consoles that cannot sign in)

| Field | Value |
|---|---|
| Status | 🟨 Partial — auth-repo rows fixed; the remaining rows are owner actions outside these repos |
| Type | Docs |
| Severity | Low |
| Confidence | Confirmed (each item compared against current code) |
| Mode | Both |
| Component | maintainerd-auth `docs/overview.md`, `docs/openapi.yaml`, `docs/features/clients.md`, `CLAUDE.md`, `AGENTS.md`, `internal/app/issuer_allowlist.go`, `internal/client/config_mapping.go`; maintainerd `CLAUDE.md`; maintainerd-dev `README.md`; plan `08-sdk.md`; workspace `auth-environment-variables.md` |
| Standard | — |

## Summary
Several authoritative-looking documents contradict the code, which compounds the integration confusion above. None is dangerous on its own. Together they send integrators and contributors toward wrong mental models.

## Evidence
| Location | Says | Reality |
|---|---|---|
| `maintainerd-auth/docs/overview.md:37` | "**One instance = one tenant.** There is no multi-tenancy within a single running process." | Multi-tenant by subdomain (`docs/features/multi-tenancy.md:3,28`). |
| `overview.md:412,415` | OIDC provider "In progress"; "CORS on public port: Planned" | Both shipped (`handler_discovery.go`, `middleware/cors.go`, `client/cors_origins.go`). |
| `overview.md:73,82,151,202`; `maintainerd-auth/CLAUDE.md:8-10`; `AGENTS.md` | Frontends live in the `maintainerd-auth-console` / `maintainerd-auth-identity` repos | They are `maintainerd-auth/web/console` and `web/identity` (single repo, `maintainerd-dev/README.md` intro). |
| `overview.md:375` | Refresh token TTL 7 days | Default policy is 30 days (`docs/features/oauth2-oidc.md:163`, `secpolicy/defaults_setting.go:43`). |
| `maintainerd-auth/docs/openapi.yaml:14-18` + `:1609,1625,1641` | `/.well-known/*` paths under servers `http://localhost:808x/api/v1` | Discovery and JWKS are at the router root (`internal/oauth/routes.go:185-187`). Generated clients call `/api/v1/.well-known/...` and get 404. |
| `maintainerd-auth/docs/features/clients.md:99,169` | `cors_origin_uri` grants credentialed, tenant-scoped CORS | Uncredentialed and deployment-wide (`cors.go:36-45`), see ECO-016. |
| `maintainerd-auth/internal/app/issuer_allowlist.go:16-19` | "The `iss` claim on an issued token is the CLIENT's domain" | `iss` = `APP_PUBLIC_HOSTNAME` (`internal/platform/jwt/issuer.go:24-29`). |
| `maintainerd-auth/internal/client/config_mapping.go:328` | "An empty allowlist is meaningful ('every scope')" | Empty means baseline OIDC scopes only (`internal/oauth/foundation.go:132-146`). |
| `maintainerd/CLAUDE.md` | A verbatim copy of auth's CLAUDE.md (auth ports, auth repos) | Core's actual layout is not described. |
| `maintainerd-dev/README.md:273-276` | "**Neither console can sign in** … no audience grant exists" | Setup now creates non-system console clients with API grants (`maintainerd-auth/internal/setup/service_setup_provision.go:732-756,776`). |
| `plan/08-sdk.md:13` | JS package `@maintainerd/sdk` | Published as `@maintainerd/maintainerd-sdk-javascript` (`package.json:2`). |
| Workspace `auth-environment-variables.md` | `APP_PUBLIC_HOSTNAME="http://…"`, deprecated `ACCOUNT_HOSTNAME`/`AUTH_HOSTNAME` | `https` issuer and `APP_FRONTEND_*` (`docs/contributing/environment-variables.md:23-26,156`). **This file also contains plaintext credential values.** It is not under version control, but the values should be rotated and removed from the file. |

## Impact / failure scenario
Integrators trust the overview ("one tenant", "CORS planned") and design around limitations that do not exist. Generated OpenAPI clients 404 on discovery. Contributors follow CLAUDE.md to non-existent repos. Operators believe the consoles cannot sign in.

## Root cause
Documentation was not updated alongside the repo consolidation, the multi-tenancy work, and the CORS redesign.

## Recommended fix
Update each row above. Move `.well-known` paths in OpenAPI to a root-level `servers` override (OpenAPI 3.1 path-level `servers`). Give core its own CLAUDE.md. Add a docs-lint CI step that greps for known-stale phrases (`maintainerd-auth-console`, "One instance = one tenant"). Rotate and delete the credentials in the workspace env notes.

## Acceptance criteria
- [ ] Every row is corrected, or deleted with a pointer to the authoritative doc.
- [ ] OpenAPI-generated clients reach `/.well-known/openid-configuration`.

## Tests to add
- A docs-lint job; an OpenAPI path test that resolves `.well-known` against the live router.

## Related
ECO-016, ECO-026.

## Fix 2026-11-28 (sweep)
- `docs/overview.md`: multi-tenant by subdomain (not "one instance = one tenant"); the frontends are `web/console` / `web/identity` in this repo; refresh token default 30 days (`refresh_token_ttl_days`); OIDC discovery/JWKS, the frontend init endpoint (`GET /tenant/{name}`), health probes and public CORS marked Done.
- An empty `allowed_scopes` means the baseline OIDC scopes, not "every scope" (`internal/client/config_mapping.go` comment, `docs/features/clients.md`).
- OpenAPI `.well-known` servers were already fixed by HYG-002; `internal/app/issuer_allowlist.go` no longer exists; `docs/features/clients.md` already describes CORS as uncredentialed and deployment-wide.
- Not changed: the repo's `CLAUDE.md` still names the separate frontend repos (left for the owner, as it is the agent instruction file); no docs-lint CI step was added.

## Fix 2026-12-03
- Not changed in this pass: maintainerd-dev had uncommitted changes and was skipped; core holds uncommitted work; `plan/` is not a git repo and is outside the scope.
- **Owner actions**:
  - maintainerd `CLAUDE.md`: still a copy of the old auth workspace file (it lists `maintainerd-auth-console` / `-identity`). Replace it with core's own layout (`cmd/server`, `internal/{authctrl,steward,setup,grpcserver,platform}`, `web/console`).
  - maintainerd-dev `README.md:273-276` ("Neither console can sign in"): delete it once that repo's in-flight README edit lands.
  - `plan/08-sdk.md:12`: `@maintainerd/sdk` → `@maintainerd/maintainerd-sdk-javascript`.
