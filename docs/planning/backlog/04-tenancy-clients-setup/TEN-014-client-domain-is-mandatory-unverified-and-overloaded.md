# TEN-014: A client's `domain` is a required, unverified free-text field with four unrelated jobs, including deciding who may use the account self-service API

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/client/validation_client.go`, `internal/client/service_client.go` (`IsFirstPartyClient`, `registerIssuer`, `Create`, `Update`), `internal/app/issuer_allowlist.go`, `internal/platform/jwt/issuer.go`, `internal/authn/service_login.go` |
| Standard | OIDC Core §2 / RFC 8414 §2 (issuer identifies the AS); OAuth 2.0 Security BCP (RFC 9700) §2.1 |

## Summary
Every client must carry a `domain` (hostname or https URL, any path). Nothing checks it against the client's redirect URIs or anything else the app actually controls. That one value is used for four unrelated things:
1. Logins are refused for clients without it.
2. A `domain` with the same registrable domain as `APP_PUBLIC_HOSTNAME` makes the client "first-party", which unlocks `/account`, `/mfa` and the other self-service routes for its tokens.
3. It is added to a deployment-wide JWT `iss` allow-list.
4. It is a legacy `iss` fallback.

The owner's model ("register redirect URIs/domain and it works") leaves room for the operator to type a domain. But here that typed value is a security decision (first-party) that is never cross-checked against where the app's codes are actually delivered.

## Evidence
`internal/client/validation_client.go:16-19,37-43` — required, pattern-only:
```go
var clientDomainPattern = regexp.MustCompile(`^(https://)?[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?(:[0-9]{1,5})?(/.*)?$`)
...
validation.Field(&r.Domain,
	validation.Required.Error("Domain is required"),
```
`internal/client/service_client.go:338-353` — first-party is decided from this unverified value. The doc comment says the client is trusted "because they are DEPLOYED on this domain", but nothing verifies deployment:
```go
if c.Domain == nil {
	return false
}
return shared.SameRegistrableDomain(*c.Domain, config.AppPublicHostname)
```
`service_client.go:2813-2817` + `:696` (Create) + `:1178` (Update) — each client's domain goes into the process-global accepted-issuer list. In Create this happens before the transaction commits, so a failed create still leaves its domain accepted. `internal/app/issuer_allowlist.go:34-39` seeds the list from every tenant's client domains.

`internal/platform/jwt/issuer.go:24-29` — `iss` is the client domain only when `APP_PUBLIC_HOSTNAME` is unset (legacy).

`internal/authn/service_login.go:290-293` (and magic link, SMS, register, MFA) — a client without `domain` cannot log anyone in, even though `iss` no longer needs it.

## Impact / failure scenario
- A tenant admin registers a third-party app with `domain = anything.<platform eTLD+1>` and `redirect_uri = https://partner.example/cb`. Tokens delivered to `partner.example` are treated as first-party. With them, the partner can change the user's email and password, revoke sessions and remove MFA through the self-service API (`internal/server/router.go:276-294`, `RequireFirstPartyClient`). Consent-based third-party isolation is defeated by one form field.
- Any tenant admin can add arbitrary values to the deployment-wide issuer allow-list. The allow-list's semantics are owned by the JWT area (see Related).
- Clients created outside the console path (DCR, TEN-013) have no domain and silently cannot log in.
- Operators are made to supply a value whose meaning they cannot see; it is required, but its only visible job (`iss`) no longer exists.

## Root cause
`domain` was the token issuer. When `iss` moved to the authorization server's own host, the field's other uses (first-party boundary, login precondition, issuer allow-list) were kept, without verifying the value against redirect URIs.

## Recommended fix
- Derive first-party status from redirect URIs: a client is first-party only if every registered `redirect_uri` (and CORS origin) shares the registrable domain with `APP_PUBLIC_HOSTNAME`. Keep `domain` as display/metadata only, or remove it.
- Remove the empty-domain login refusal (or replace it with "client has at least one redirect URI" for interactive grants).
- Stop registering client domains as accepted issuers once legacy tokens have expired. Until then, register only after the transaction commits and scope the list per tenant.
- If the field stays, make it optional and validate it as a bare host. Derive it automatically from the first redirect URI when omitted, which matches the owner's "register redirect URIs and it works".

## Acceptance criteria
- [ ] A client whose `domain` is same-site but whose redirect URIs are not is NOT first-party.
- [ ] A client created without `domain` can complete hosted login.
- [ ] A rolled-back client create does not change the accepted-issuer set.

## Tests to add
- `IsFirstPartyClient` table tests with mixed `domain`/redirect-host combinations.
- Login service test: client with redirect URIs and no domain → success.
- `Create` failure path: issuer allow-list unchanged.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [TOK-009](../01-tok-cross-domain/TOK-009-first-party-decided-by-unverified-domain-etld1.md)
TEN-013 (DCR clients have no domain), TEN-012. JWT/CORS area: accepted-issuer allow-list semantics (`internal/platform/jwt`); this ticket only covers who can write to it. Authn area: `RequireFirstPartyClient`.

## Re-audit 2026-11-28
Still valid; evidence re-read at the same lines (`validation_client.go:16-19,37-42,99-104`, `service_client.go:338-353,694-696,1177-1178,2806-2817`, `internal/app/issuer_allowlist.go:34-59`, `internal/platform/jwt/issuer.go:24-29`).
- `RequireFirstPartyClient` (`internal/platform/middleware/first_party_middleware.go:78-84`, mounted at `internal/server/router.go:282`) relies only on `IsFirstPartyClient`, so the first bullet of the Impact section is the whole account surface (email, password, sessions, MFA, export) handed to an app whose codes go to any external host. Re-audit view: that bullet alone is High.
- Issuer allow-list side (hijacking federated issuers via `jwt.IsSelfIssued`, per-process, never pruned) is tracked in TOK-013; not duplicated here.
- Fix note (rule 5): deriving first-party from redirect/CORS hosts keeps the seeded console and identity apps first-party, because their seeded URIs are on the platform's own hosts (`internal/setup/seeder/007_client_uri.go:21-40`).

## Fix 2026-11-28
Done (contained, in `internal/client`):
- `IsFirstPartyClient` now also needs at least one `redirect_uri`, and every one of them must share the registrable domain with `APP_PUBLIC_HOSTNAME`. A same-site `domain` with a `partner.example` callback is no longer first-party. The seeded console/identity apps stay first-party (their redirects are on the platform hosts). Test: `TestClientService_IsFirstPartyClient`.

Left open:
- `domain` is still required, and the login refusal for clients without one is in `internal/authn` (another fixer's area).
- Issuer allow-list registration (before commit, never pruned) belongs to the JWT area / TOK-013.
- Doubt: a setup-registered console whose redirect URIs are off `APP_PUBLIC_HOSTNAME`'s site (e.g. `http://localhost:3000` against a remote public hostname) is now third-party. That is the intended rule, but it may surprise a mixed dev setup.

## Fix 2026-11-28 (sweep)
- Not changed. Making `domain` optional needs the login refusal in `internal/authn` and the migration; DCR (TEN-013) now fills `domain` from the redirect URI.

## Fix 2026-11-28 (sweep 4)
- Not changed: making `domain` optional needs the login refusal in `internal/authn` and the client migration changed together, and token `iss` no longer depends on it; not attempted this sweep.

## Fix 2026-12-03
- `domain` is optional. `ClientCreateRequestDto`/`ClientUpdateRequestDto` drop `Required` (a set domain must still be a host or https URL, 3–253 chars); `clientService.Create`/`Update` store an empty value as NULL. The column was already nullable (`019_create_clients_table.go`), so no migration.
- Sign-in no longer refuses a client without a domain: password login and the MFA-verify step (`service_login.go`), SMS login, magic link, registration (both paths) and backup-code recovery (`user/service_account.go`).
- The four jobs from the ticket: (1) login refusal — removed; (2) first-party — unchanged and fail-closed: a client without a domain is never first-party, and one with a domain also needs every redirect URI same-site (earlier fix); (3) issuer allow-list — no longer exists on HEAD; (4) `iss` — always `APP_PUBLIC_HOSTNAME` (`jwt.TokenIssuer`), the domain is only a fallback when that is unset.
- Console: Domain field no longer required (`clientSchema.ts`, form; TS not compiled). DCR keeps filling it from the first redirect URI.
- Tests: `TestClientCreateRequestDto_Validate/domain_is_optional_(TEN-014)` (was `missing domain`, asserting the old rule), `TestLoginPublic/success_for_a_client_without_a_domain` (failed with "authentication failed" before).
