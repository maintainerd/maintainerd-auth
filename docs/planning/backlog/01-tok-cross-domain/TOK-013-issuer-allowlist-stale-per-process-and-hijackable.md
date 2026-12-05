# TOK-013: Issuer allowlist is a stale, per-process, never-pruned set of free-text client domains that now protects nothing and can hijack federated-issuer routing

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (re-audit 2026-11-28: `internal/platform/jwt/token_type.go` read in full; `IsSelfIssued` at `:152-165`, `AddAcceptedIssuer` at `:126-137`, `validateIssuerClaim` at `:192-209` behave as described). To confirm at runtime: create a client with `domain=https://accounts.google.com` on replica A, then send a Google ID token as Bearer to replica A. Expect 401 (classified first-party), while replica B still runs the federation path. |
| Mode | Both |
| Component | `internal/app/issuer_allowlist.go`; `internal/platform/jwt/issuer.go`; `internal/client/service_client.go:696, 1178, 2806-2817`; `internal/setup/seeder/006_client.go:237-241`; `internal/platform/middleware/multi_issuer_middleware.go:210-249`; `internal/platform/jwt/jwt.go:1172-1183` |
| Standard | RFC 7519 §4.1.1, OIDC Core §3.1.3.7 (exact issuer match) |

## Summary
`APP_PUBLIC_HOSTNAME` is a required variable, so every token carries one issuer, and the client-domain fallback in `jwt.TokenIssuer` cannot run. The validator still accepts **every registered client domain** as a valid `iss`. That list is seeded at boot, extended in memory only on the replica that handled a client create or update, and never pruned. The multi-issuer middleware consults the same list to decide "is this token ours?". As a result:
- any principal with `client:create` can register a client whose `domain` equals an external IdP's issuer and break token federation with that IdP for **all** tenants;
- behaviour differs per replica until restart;
- several comments still justify the list with a model that no longer exists ("iss is the client's domain"; "iss mismatch prevents cross-tenant replay"). With one global issuer, tenant isolation actually comes from `client_id`/`tenant_id`.

## Evidence
1. The issuer is mandatory: `config.go:161-163` with `env.go:12-17` (an empty value is an error). `issuer.go:24-29` therefore always returns `APP_PUBLIC_HOSTNAME`.
2. The allowlist is seeded with every client domain (`issuer_allowlist.go:29-59`):
   ```go
   Where("domain IS NOT NULL AND domain <> '' AND deleted_at IS NULL").
   Distinct().Pluck("domain", &domains).Error
   ...
   jwt.SetAcceptedIssuers(domains)
   ```
   It is extended per replica on create and update (`service_client.go:696, 1178` → `registerIssuer` at `:2813-2817` → `jwt.AddAcceptedIssuer`). There is no removal path.
3. The allowlist decides routing. `multi_issuer_middleware.go:230-235`:
   ```go
   if iss == "" { return false }
   if jwtlib.IsSelfIssued(iss) { return true }
   ```
   A first-party classification sends the token to `ValidateTokenWithContext` (maintainerd keys), which yields 401 (`:106-112`).
4. The domain is free text accepted by `^(https://)?[a-zA-Z0-9]…$` (`validation_client.go:19`), so `https://accounts.google.com` is a valid client domain.
5. Stale rationale: `issuer_allowlist.go:16-19`, `service_client.go:2808-2812`, `multi_issuer_middleware.go:212-223` and `multi_issuer_first_party_test.go:11-16` all say tokens carry the client domain. `jwt.go:1172-1176` says an unmatched `iss` is what stops tenant-A tokens being used as tenant-B tokens. That has not been true since `jwt.TokenIssuer`.

## Impact / failure scenario
A tenant admin (any tenant) creates a client "Google helper" with `domain=https://accounts.google.com`. On the replica that processed it, and on every replica after the next restart, every Bearer token from Google is treated as a maintainerd token and rejected. Mode B federation with Google breaks for every tenant until the client is deleted **and** every replica restarts (removal never shrinks the in-memory set).

## Root cause
The allowlist is a leftover from the per-client-issuer design. It was kept for backward compatibility but never retired, and it is not shared across replicas.

## Recommended fix
1. Accept exactly one issuer: the normalized `APP_PUBLIC_HOSTNAME` (see TOK-019). Delete `seedAcceptedIssuers`, `registerIssuer`, `registerSeededIssuer` and `AddAcceptedIssuer`.
2. If tokens minted before the change must stay valid, add a time-boxed legacy flag (the longest token lifetime is a 7-day refresh). After that window the client-domain set can go.
3. `isFirstPartyIssuer` becomes an exact match against the configured issuer.
4. Rewrite the stale comments to state where tenant isolation really comes from (`client_id` → tenant, `tenant_id` claim).

## Acceptance criteria
- [ ] A token whose `iss` is a client domain (and not the configured issuer) is rejected after the migration window.
- [ ] No client attribute can change how a foreign issuer is routed.
- [ ] Identical behaviour on every replica.

## Tests to add
- `jwt`: only the configured issuer validates; a former client-domain issuer fails.
- Middleware: with a client domain equal to a federated issuer, federated tokens still follow the federation path.

## Related
TOK-005, TOK-006, TOK-019. See 04-tenancy-clients-setup (client domain semantics).

## Re-audit 2026-11-28
`token_type.go` was read this time, so the inferred behaviour is now confirmed. One more failure mode of the same root cause:
- If `seedAcceptedIssuers` fails at boot (DB error, `internal/app/issuer_allowlist.go:40-47`), the allowlist stays empty and `validateIssuerClaim` falls back to accepting only `APP_PUBLIC_HOSTNAME` (`token_type.go:197-203`). The first client create/update after that calls `AddAcceptedIssuer` (`internal/client/service_client.go:2813-2817`), which builds a set containing **only that client domain** (`token_type.go:133-136`). From then on the configured issuer is no longer accepted (`:205-207`) and every token this server mints is rejected until restart.
- Matching is also inconsistent: the fallback and `IsSelfIssued` trim a trailing `/` (`:199-200`, `:153-160`), the populated-set check does not (`:205`). See TOK-019.
The recommended fix (accept exactly one normalized issuer) removes both; it keeps fail-closed issuer checking.

## Fix 2026-11-28
The issuer check accepts exactly one issuer, `jwt.TokenIssuer("")` (normalized `APP_PUBLIC_HOSTNAME`, TOK-019). `IsSelfIssued` and `validateIssuerClaim` (`internal/platform/jwt/token_type.go`) compare against it; nothing validates when it is unset. The allowlist set, `AddAcceptedIssuer`, `seedAcceptedIssuers` (`internal/app/issuer_allowlist.go`, deleted), `registerIssuer` (`internal/client/service_client.go`) and `registerSeededIssuer` (`internal/setup/seeder/006_client.go`) are removed. `isFirstPartyIssuer` (multi-issuer middleware) is now exact (`IsSelfIssued`), so no client domain can capture a federated issuer, and replicas behave the same. Stale comments now say tenant isolation comes from `client_id`/`tenant_id`.
- No legacy window: since `jwt.TokenIssuer` every token already carries `APP_PUBLIC_HOSTNAME`, and the "seeding failed" fallback accepted only that, so tokens minted under a client domain were already unaccepted on any replica whose seeding failed.
- `SetAcceptedIssuers`/`ResetAcceptedIssuers` are kept as deprecated no-ops only because tests in `authn`, `idp`, `iam`, `dashboard`, `secpolicy`, `oauth` still call them (they also set `AppPublicHostname`, so they pass). Remove the calls and the shims when those lanes are free.
- Tests: `jwt` `TestValidateToken_OnlyTheConfiguredIssuer`; middleware `TestIsFirstPartyIssuer`. Both failed against the old `token_type.go`.
