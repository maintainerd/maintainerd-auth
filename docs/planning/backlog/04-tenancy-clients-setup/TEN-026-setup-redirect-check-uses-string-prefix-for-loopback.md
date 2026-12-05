# TEN-026: Setup's redirect URI check treats any string starting with `http://localhost` as loopback

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem (gRPC SetupService `EnsureConsoleClient`, bootstrap-credential holder) |
| Component | `internal/setup/service_setup_provision.go` (`validateHTTPSURIs`, `EnsureConsoleClient`) |
| Standard | RFC 8252 §7.3 / §8.3; RFC 9700 §2.1 / §4.1.3; OIDC Core §3.1.2.1 (no fragment) |
| Found | Re-audit 2026-11-28 |

## Summary
`EnsureConsoleClient` validates its redirect and post-logout URIs with its own helper, `validateHTTPSURIs`. The helper decides "loopback" with a string prefix: `http://localhost` or `http://127.0.0.1`. So `http://localhost.attacker.example/cb`, `http://127.0.0.1.nip.io/cb` and `http://localhost@attacker.example/cb` all pass as "loopback", which puts a plain-http redirect to a routable host on the console client. The helper also does not reject fragments or userinfo. The management API validates the same kind of value with `client.ValidateRegisteredRedirectURI`, which parses the URL and only accepts IP loopback. So the two client-registration paths apply different rules to the same field.

## Evidence
`internal/setup/service_setup_provision.go:877-897`:
```go
lower := strings.ToLower(uri)
isLoopback := strings.HasPrefix(lower, "http://localhost") || strings.HasPrefix(lower, "http://127.0.0.1")
if !strings.HasPrefix(lower, "https://") && !isLoopback {
```
`service_setup_provision.go:540-550`: used for `redirect_uris` and `post_logout_redirect_uris`. Callers: only `EnsureConsoleClient`, reached through gRPC `SetupGRPCHandler.EnsureConsoleClient` (`internal/setup/handler_setup_grpc.go:264-265`).

`service_setup_provision.go:732-756`: the client it registers is a public SPA with `RequireConsent=false`. `:622-656`: the redirect origins also become `cors_origin_uri` rows.

`internal/client/redirect_match.go:301-348`: the management-API validator parses the URI, rejects fragments and embedded credentials, and allows `http` only when `net.ParseIP(host).IsLoopback()`.

`internal/setup/service_setup_provision_test.go:76`: the only test covers real `localhost:3000` and `127.0.0.1:3000`, with no negative prefix cases.

## Impact / failure scenario
Only the bootstrap-credential holder can call this, and only while setup is open, so it is not an anonymous attack. A typo or a tampered orchestrator config (`http://localhost.example.com/auth/callback`) registers a plain-http, routable redirect target on a consent-less console client. Authorization codes for operators then travel in clear text to that host, and its origin is also added to the CORS allow-list. This is mainly a uniformity gap: the same field is validated two different ways.

## Root cause
Setup grew its own small validator instead of reusing the client package's registration validator. The prefix shortcut was meant to allow local development (`http://localhost:<port>`), as its doc comment says.

## Recommended fix
Parse the URI and check `Hostname()` exactly. Either reuse `client.ValidateRegisteredRedirectURI(shared.ClientTypeSPA, uri)` plus the existing wildcard check, or keep the helper and replace the prefix test with `u.Scheme == "http" && (u.Hostname() == "localhost" || isLoopbackIP(u.Hostname()))`, and reject `u.User != nil` and fragments.
Preserves: setup's deliberate `http://localhost:<port>` allowance for local development. The current test at `service_setup_provision_test.go:76` keeps passing. If `ValidateRegisteredRedirectURI` is reused, align it with the TEN-024 decision first so that `localhost` stays accepted here.

## Acceptance criteria
- [ ] `http://localhost.attacker.example/cb`, `http://127.0.0.1.nip.io/cb` and `http://localhost@attacker.example/cb` are rejected by `EnsureConsoleClient`.
- [ ] `http://localhost:3000/cb`, `http://127.0.0.1:3000/cb` and `https://console.example.com/auth/callback` are still accepted.
- [ ] URIs with a fragment or userinfo are rejected.

## Tests to add
- Table entries in `service_setup_provision_test.go` for the prefix-bypass cases, fragment and userinfo.

## Related
TEN-024 (API path rejects `http://localhost`; the two paths should share one rule). TEN-016 (other `EnsureConsoleClient` issues). TEN-012 (setup derives CORS origins from these redirects, so a bad redirect also widens CORS).

## Fix 2026-11-28
`validateHTTPSURIs` now keeps its wildcard ban and then calls `client.ValidateRegisteredRedirectURI(spa, uri)`, the management API's validator, which parses the host (shared localhost/loopback rule from TEN-024) and rejects fragments and userinfo. So both registration paths apply one rule. `http://localhost:3000/cb` and `http://127.0.0.1:3000/cb` are still accepted.

Tests: `TestValidateHTTPSURIs/rejects_prefix_look-alikes,_fragments_and_userinfo` (localhost.attacker.example, 127.0.0.1.nip.io, localhost@attacker.example, fragment, userinfo).
