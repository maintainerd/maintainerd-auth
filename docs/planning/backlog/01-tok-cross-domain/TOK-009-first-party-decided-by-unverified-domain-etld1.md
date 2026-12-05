# TOK-009: "First-party" is decided by the eTLD+1 of an unverified, free-text client domain: owner apps on other domains are locked out of self-service, while any client creator can claim the platform's domain

> 🔁 **Duplicate of [TEN-014](../04-tenancy-clients-setup/TEN-014-client-domain-is-mandatory-unverified-and-overloaded.md)** (lead review 2026-10-15). Fix and track on TEN-014; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TEN-014](../04-tenancy-clients-setup/TEN-014-client-domain-is-mandatory-unverified-and-overloaded.md) |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/client/service_client.go:301-353`; `internal/platform/middleware/first_party_middleware.go`; `internal/server/router.go:273-295`; `internal/client/validation_client.go:16-19, 37-42` |
| Standard | RFC 9700 §2.3 (least privilege for tokens); OWASP ASVS V4.1 (access control from trusted attributes) |

## Summary
The whole self-service surface (`/account`, `/profiles`, `/mfa`, trusted devices, erasure, identity linking) sits behind `RequireFirstPartyClient`. A client counts as first-party when its **`domain` column** shares an eTLD+1 with `APP_PUBLIC_HOSTNAME`. That column is free text, validated only by a hostname regex and never tied to redirect URIs or proven ownership. The rule is wrong both ways:
- The owner's own app on another registrable domain can never use the account API. It gets 403 "issued to a third-party application".
- Any principal with `client:create` can label a client with the platform's domain while its redirect URIs point anywhere, and its tokens then get full account-management power.

## Evidence
1. `service_client.go:338-353`:
   ```go
   if c.Domain == nil { return false }
   return shared.SameRegistrableDomain(*c.Domain, config.AppPublicHostname)
   ```
2. The domain is self-asserted (`validation_client.go:19`): `^(https://)?[a-zA-Z0-9]([a-zA-Z0-9.-]*…)?(:[0-9]{1,5})?(/.*)?$`. It is required on create and update (`:37-42`, `:99-104`) and never compared with `client_uris`.
3. The guard (`first_party_middleware.go:80-85`) returns 403 "this token was issued to a third-party application and cannot manage the account" when the resolver says no. It covers every route in `router.go:274-295`.

## Impact / failure scenario
- Owner runs `app.ownerco.com` against `identity-api.auth.maintainerd.dev`. A "change my password" button in their own app is impossible. Every account action has to bounce the user to the hosted identity app.
- A tenant admin, or a provisioning principal with `client:create`, creates client "Helper" with `domain=x.auth.maintainerd.dev` and `redirect_uri=https://evil.example/cb`. Users who sign in to Helper (consenting to `openid profile`) hand it tokens that can change their email and password, remove MFA, export PII, and erase the account.

## Root cause
Trust is derived from an attribute the client registrant controls. "Same-site cookie reachability" is also conflated with "may manage the account".

## Recommended fix
Target model, as in Auth0's My Account API and Keycloak's `account` client roles:
1. Define an explicit **Account API** audience (for example `{issuer}/account`) with scopes such as `account:read`, `account:write`, `account:mfa`, `account:sessions`.
2. A client may request these scopes only if an explicit, privileged flag (`trusted_first_party`) is set. Only the system tenant's admins, or the tenant owner with step-up, can set it, and every change is audited. The flag is not derived from `domain`.
3. `RequireFirstPartyClient` becomes: token `aud` includes the Account API, the scope is present, and the client is still flagged. The seeded identity client gets the flag at seed time.
4. Interim hardening, if the domain model stays for now: compute the comparison from the hosts of the client's **registered redirect URIs**, and forbid non-system-tenant clients from registering a domain under the platform's eTLD+1.

Trade-off: one more admin setting. In exchange, external first-party apps work on any domain, which meets the owner's bar, and trust is no longer self-asserted.

## Acceptance criteria
- [ ] A client on any domain with the trusted flag and Account API scopes can call self-service endpoints.
- [ ] A client whose `domain` merely matches the platform eTLD+1 gains nothing.
- [ ] Setting the flag requires system-tenant or owner privilege plus step-up, and is audited.

## Tests to add
- Middleware tests: flagged + scope gives 200; unflagged with a matching domain gives 403; flagged without scope gives 403.
- Client service test: a non-system tenant cannot set the flag.

## Related
TOK-001. See 04-tenancy-clients-setup (client model), 03-authn (account API).
