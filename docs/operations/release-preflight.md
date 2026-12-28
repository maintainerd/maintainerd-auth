# Release Pre-Flight & Sign-Off

Run this checklist immediately before publishing the GitHub release. Publishing it creates the `vX.Y.Z` tag, and the tag starts `.github/workflows/release.yml`, which scans, signs and pushes the image to Docker Hub and puts `docs/releases/vX.Y.Z.md` on the release as its notes. It covers checklist items **K3** (clean-DB migration proof), **K4** (end-to-end smoke), and **K7** (security & scale sign-off). Automated gates (K1 build/test/lint, K2 frontend build, K5 image build, K6 secret scan) run in CI; this document is the human gate.

## First: write the documents

A release needs its notes, a test report and a security report, and SECURITY.md has to link to them. [Releases](../releases/README.md) says what goes into each and how to write them. The release job refuses to publish without them; check it before:

```bash
node scripts/release/docs.mjs --check vX.Y.Z
```

## Then: rehearse the release

Run the **Release** workflow by hand on `main` (`gh workflow run release.yml --ref main`). It builds, scans and signs as a release does, and publishes neither a version tag nor `latest` nor the GitHub release. Create the tag only after it is green: a release that stops halfway leaves a tag without an image.

## K3 — Migrations apply cleanly from an empty database

```bash
# Throwaway Postgres, fresh volume:
docker run --rm -e POSTGRES_PASSWORD=pw -e POSTGRES_DB=auth -p 5433:5432 postgres:17-alpine &
# Point the app at it and start once; migrations run at boot (advisory-locked, ordered).
DB_HOST=localhost DB_PORT=5433 DB_NAME=auth DB_USER=postgres DB_PASSWORD=pw \
  <other required env> go run ./cmd/server &
# Confirm readiness (readiness gates on DB/Redis/JWKS), then stop.
curl -fsS http://localhost:8080/readyz && echo "MIGRATIONS + READY OK"
```

Pass criteria: `/readyz` returns 200 from a fresh, empty database — proving every migration (including the partitioned `auth_events`) applies from zero with no manual surgery.

## K3b — The previous release runs on this release's schema

Migrations are expand/contract from v0.2.0 ([database-migrations.md](../contributing/database-migrations.md#from-the-v020-tag-expandcontract)): the previous release must keep serving after `auth migrate` has applied this release's migrations, which is what a rolling update and a rollback do (PLT-037).

```bash
# Schema N: this release's migrate step on a database the previous release created.
docker run --rm --env-file prod.env xreyc/maintainerd-auth:<previous> &   # creates schema N-1; stop it once /readyz is 200
docker run --rm --env-file prod.env xreyc/maintainerd-auth:<candidate> migrate
# Release N-1 on schema N, as an old replica mid-rollout:
docker run --rm --env-file prod.env -e MIGRATE_ON_BOOT=false xreyc/maintainerd-auth:<previous> &
curl -fsS http://localhost:8080/readyz && echo "N-1 ON SCHEMA N OK"
```

Pass criteria: the previous release logs the unknown migrations, reaches `/readyz` 200, and signs a user in.

## K4 — End-to-end smoke (through nginx, not raw ports)

Exercise each path via the local hosts (`console.auth.maintainerd.local`, `identity.auth.maintainerd.local`):

- [ ] Identity: password login, registration (normal + `screen_hint=signup` + invite), MFA enroll then login, OAuth `authorize → token` (with PKCE), logout, lockout/429 screens.
- [ ] Console: login (cookie-based), and one create/read/update/delete on each admin domain (tenants, clients, APIs, roles, permissions, users, identity providers, registration flows, invites, webhooks, audit events).
- [ ] Admin operability: IdP test-connection, webhook delivery list + replay, audit export, client↔IdP connection edit.
- [ ] Branding renders per-client; `/openapi.json` served on the control-plane port.

The browser suite (`web/e2e`) covers most of this without nginx. Run by hand: sign-up from a link (`screen_hint=signup`, sign-up open and closed), a webhook that reaches a real HTTPS endpoint and its replay and retries (`OUTBOUND_ALLOWED_HOSTS` opens an internal one), a client with its own theme through sign-in and consent, and sign-in to both apps through nginx. CI's *Docker image* job starts the quickstart with the built image; the binary alone does not prove the image (PLT-061).

## K7 — Security & scale sign-off

Attach evidence for each before tagging:

- [ ] **CI green:** build, `go test -race`, golangci-lint/vet/staticcheck/gosec, `govulncheck`, coverage floor, license scan, Gitleaks (full history), CodeQL/Semgrep/Snyk.
- [ ] **Frontend green:** both apps `tsc -b` + `vite build` + `npm audit --audit-level=high`.
- [ ] **J4 load run:** k6 summary + `EXPLAIN (ANALYZE)` plans from `./load-testing.md` — p95 targets met, no seq scans on hot paths at 1M+ rows.
- [ ] **J5 manual abuse pass:** attempted enumeration (register generic message confirmed), brute-force → lockout/429, IDOR (cross-tenant UUID → 404), open-redirect (return_to/callback rejected), CSRF on cookie endpoints, refresh-token reuse → family revoked.
- [ ] **J6 OIDC conformance:** the **OpenID conformance** job of the Nightly workflow (`.github/workflows/nightly.yml`) is green on the release commit (dispatch it on the tag if the night did not run it): no `FAILED` module and no `WARNING` outside `tests/conformance/warnings-allowlist.json`. Attach its `conformance-results` artifact and review every `REVIEW` module's screenshot (see `conformance.md`).

## K8 — Edge & runtime hardening

The production edge and container runtime must be configured for an auth service.
See [Production Edge & Security Hardening](edge-and-security-hardening.md).

- [ ] **Proxy header buffers ≥ 16k** at the edge (ingress `proxy-buffer-size: "16k"` or nginx `proxy_buffer_size 16k`). Verify a real `POST /api/v1/login` **through the production-shaped edge** returns `200` with `Set-Cookie` — not `502 upstream sent too big header`.
- [ ] **Non-root secrets readable:** container runs as uid 65532 and boots clean; mounted Secret/cert volumes use `defaultMode: 0440` (or secrets come from env / a secret manager). No `permission denied` on gRPC/TLS material.
- [ ] **Forwarded headers trusted from the edge only:** `X-Forwarded-Proto`/`-For` forwarded by the edge; `TRUSTED_PROXY_CIDRS` set to the edge range; `TRUST_ALL_PROXIES` is **not** set in prod.
- [ ] **Port exposure split:** only `:8081` (data API) and `:3001` (identity) are internet-facing; `:8080` (control), `:3000` (console), `:8082` (metrics), `:50051` (gRPC) are private/VPN-only.
- [ ] **Hardened securityContext** applied (`runAsNonRoot`, `readOnlyRootFilesystem` + `/tmp` emptyDir, drop `ALL` caps, `seccompProfile: RuntimeDefault`), `DB_SSLMODE=verify-full` (`require` encrypts without checking the certificate), `REDIS_TLS=true` or a `rediss://` `REDIS_ADDR`.

Sign-off: _name / date / commit SHA_ recorded in the GitHub release notes. Only push the release tag once every box above is checked.
