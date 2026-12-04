# ADR-0002: CORS origins come from client registrations, deployment-wide and without credentials

- Status: accepted
- Date: 2026-12-04
- Tickets: TEN-012, TEN-022, ARC-021

## Context

A third-party single-page app on its own domain completes the redirect leg of
authorization code + PKCE with a top-level navigation, which CORS does not
police, and then calls `/oauth/token` with `fetch()`, which it does. If the
token host does not allow the app's origin, the browser blocks the exchange
even though the code is valid, and the server never sees the failure.

The token endpoint sits on the shared API host. A preflight there carries
neither a tenant host nor a `client_id`, so a per-tenant allow-list has nothing
to scope by. A credentialed (`Access-Control-Allow-Credentials: true`)
deployment-wide allow-list, on the other hand, would be a cross-tenant read
primitive: any tenant registering an origin could read responses carrying
another tenant's users' cookies.

## Decision

- An origin is allowed when an active client of an active tenant registers it
  as a `cors_origin_uri`, or when it is the origin of one of that client's
  `redirect_uri`s (any client type except m2m). A redirect URI is where the
  code is sent, so its origin is the origin the app exchanges the code from
  (the Auth0/Keycloak model). Legacy `origin_uri` rows still count as extra
  origins.
- The lookup is deployment-wide, and registered origins are reflected
  **without credentials**: a PKCE SPA can read its own bearer-authenticated
  responses, but no cookie is ever exposed to a registered origin. There is no
  credentialed CORS tier at all.
- Suspended clients and tenants lose their origins (filtered on refresh).
- The decision fails closed: an unparseable origin or a lookup error denies.

Code: `internal/client/cors_origins.go` (`CORSOriginResolver`) and
`internal/platform/middleware/cors.go`.

## Consequences

- No tenant needs to be known at preflight time, which is what makes the
  feature work on the shared token host.
- Never add `Access-Control-Allow-Credentials: true` for a registered origin
  without first making the lookup tenant-scoped; doing so reopens the
  cross-tenant read.
- The registry is cached (30 s TTL, misses re-read at most once per second),
  so an operator's change takes effect within seconds and unknown-origin
  preflight floods cost at most one query per second.
