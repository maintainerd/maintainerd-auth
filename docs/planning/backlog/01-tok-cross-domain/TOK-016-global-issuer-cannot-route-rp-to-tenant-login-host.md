# TOK-016: The single global issuer cannot send an RP to its tenant's login host, and tenant-binding refusals are reported as "unknown client_id"

> 🔁 **Duplicate of [ECO-002](../08-ecosystem-sdk-integration/ECO-002-global-issuer-and-discovery-cannot-express-tenant-login-host.md)** (lead review 2026-10-15). Fix and track on ECO-002; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [ECO-002](../08-ecosystem-sdk-integration/ECO-002-global-issuer-and-discovery-cannot-express-tenant-login-host.md) |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code). To confirm at runtime: for a client in tenant `acme`, open `https://<system identity host>/oauth/authorize?client_id=<acme client>&…`. Expect `invalid_request: unknown client_id`, although the client exists and is active. |
| Mode | Both |
| Component | `internal/oauth/service_authorize.go:62-101, 255-275, 494-505`; `internal/platform/middleware/request_tenant.go:45-60`; `internal/shared/frontend.go:28-47, 84-126`; `internal/oauth/handler_discovery.go` |
| Standard | RFC 6749 §4.1.2.1 / §5.2 (accurate error codes); OIDC Discovery 1.0 §4 (issuer → metadata) |

## Summary
maintainerd has **one** issuer and discovery document for all tenants, but **per-tenant** login hosts (`{tenant}.identity…`). `/authorize` binds `client_id` to the tenant derived from the request host (Origin → X-Forwarded-Host → Host). Nothing an RP can discover tells it which tenant host to use. If the RP or user lands on the wrong host, for example the system identity host or a stale bookmark, the server refuses with `invalid_request` "unknown client_id". The message hides the real problem (wrong tenant host for an existing client) and sends integrators debugging the wrong thing. The refusal itself (hard tenant binding) is correct and should stay.

## Evidence
1. Host-to-tenant resolution: `request_tenant.go:45-58`. `ResolveTenantHost` recognizes only the configured console and identity bases plus single-label subdomains (`frontend.go:84-126`). The API host (`identity-api…`) is "not OK".
2. Bare system host maps to the system tenant: `service_authorize.go:85-90`.
3. The mismatch is reported as an unknown client (`service_authorize.go:267-275`):
   ```go
   if requestTenantID, ok := resolveRequestTenantID(ctx); ok {
       if client.TenantID != requestTenantID {
           return nil, apperror.NewOAuthInvalidRequest("unknown client_id")
       }
   } else if client.TenantID != tenantID {
       return nil, apperror.NewOAuthInvalidRequest("unknown client_id")
   }
   ```
   The same happens pre-login in `PrepareAuthorize` (`:500-504`).
4. Discovery has no tenant dimension (`handler_discovery.go:28-82`). `APP_FRONTEND_IDENTITY_HOSTNAME` holds only the **system** tenant host (`frontend.go:24-26`).

## Impact / failure scenario
A developer integrating tenant `acme`'s app follows the docs and discovery and starts login on `identity.auth.example.com/oauth/authorize?client_id=<acme client>`. The answer is "unknown client_id". They re-create clients, check copy-paste and open support tickets. With a logged-in session from tenant B on the API host, the same message appears through the fallback branch.

## Root cause
Tenant routing is implicit in the hostname, with no mechanism to derive it from `client_id`, and error text was chosen to avoid client enumeration.

## Recommended fix
1. Primary, together with TOK-002: on the API authorization endpoint, resolve the tenant **from the client** and `302` to `FrontendURL(identity, client tenant)`. The RP never needs to know the tenant host, and one global issuer remains workable.
2. On a tenant-host mismatch at the SPA host, once `redirect_uri` has been validated against the client, either redirect to the correct tenant host or return a specific error. For example: `invalid_request` with description "this application signs in at https://acme.identity.example.com", or a code such as `wrong_tenant_host`. Enumeration risk is low because the client_id and redirect_uri must already match. Log both tenant IDs at WARN.
3. Document the topology for integrators: issuer, tenant login hosts, and which one to use.
4. Larger alternative (trade-off): per-tenant issuers (`/t/{tenant}` like Keycloak realms, or `{tenant}.identity-api…` like Auth0 tenants). This gives clean per-tenant discovery and JWKS, but resource servers must then trust N issuers and the token `iss` changes per tenant. Not needed if step 1 is done.

## Acceptance criteria
- [ ] Following discovery for any tenant's client reaches that tenant's login page without the RP knowing the tenant host.
- [ ] A tenant-host mismatch produces an actionable error (or redirect), never "unknown client_id" for an existing active client with a matching redirect_uri.
- [ ] Hard tenant binding still refuses to issue codes across tenants.

## Tests to add
- `service_authorize` tests: wrong tenant host with a valid redirect_uri gives the new error or redirect; unknown client gives an unchanged error; cross-tenant issuance is still refused.

## Related
TOK-002. See 04-tenancy-clients-setup (tenant host model).
