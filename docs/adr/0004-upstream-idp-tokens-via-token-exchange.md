# ADR-0004: Upstream IdP tokens reach auth's API only through RFC 8693 token exchange

- Status: accepted
- Date: 2026-12-05
- Tickets: IDP-029, TST-004 (case 13), owner decision D5

## Context

A tenant can federate an upstream identity provider (Auth0, Cognito, Entra,
Google, Okta). Applications that already hold that provider's tokens want to
call auth's own API (`/account`, `/profile`, the management routes) without a
fresh sign-in. Two shapes were on the table:

1. **Accept upstream tokens directly** ("Mode B"): any route takes a bearer
   whose issuer is a federated provider, validates it against that provider's
   JWKS, resolves (or JIT-provisions) the local user, and authorizes the call.
2. **Exchange first** (RFC 8693): the application sends the upstream token to
   `POST /oauth/token` with `grant_type=urn:ietf:params:oauth:grant-type:token-exchange`
   and `subject_issuer`, and calls the API with the auth-issued token it gets
   back.

Accepting tokens directly makes every route a federation endpoint. It needs a
resource-server validator per provider (ID token versus access token, `typ`,
`token_use`, `azp`, audience rules that differ by vendor), it runs user
resolution and JIT provisioning on API traffic, and it lets a token whose
lifetime, revocation and claims auth does not control authorize auth's own
state. Keycloak and Auth0 take the exchange shape: an external token is
exchanged once, and the API only ever sees the platform's own tokens.

## Decision

Auth's API never accepts an upstream IdP token as a bearer. Every route
authorizes an auth-issued access token, validated by `JWTAuthMiddleware`
(`internal/platform/middleware/jwt_middleware.go`) against auth's own keys and
issuer. The supported path for an upstream token is RFC 8693 token exchange,
already built: `internal/oauth/service_token_exchange.go` (`exchangeUpstreamToken`
when `subject_issuer` is set) validates the upstream token once against the
federated provider's trust settings and issues an auth token bound to the
calling client.

A resource server that wants to trust the upstream provider directly validates
that provider's tokens itself; auth does not proxy that trust.

## Consequences

- One validator (auth's) on every API route; token lifetime, revocation, DPoP
  binding, step-up `acr` and audit all apply to every call.
- User resolution and JIT provisioning happen at exchange time, not on each
  API request, so API traffic causes no writes to `user_identities`.
- Clients that hold upstream tokens make one extra call (the exchange) and must
  be registered with the token-exchange grant.
- `MultiIssuerAuthMiddleware` (`internal/platform/middleware/multi_issuer_middleware.go`)
  still resolves foreign issuers on the public router, but no route accepts the
  result: each route group re-runs `JWTAuthMiddleware`, which refuses a token
  auth did not issue. Retiring that foreign-issuer path is follow-up work; it
  must not be "fixed" into accepting upstream tokens on a route without a new
  ADR that supersedes this one.
