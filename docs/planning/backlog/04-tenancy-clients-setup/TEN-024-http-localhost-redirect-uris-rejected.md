# TEN-024: `http://localhost:<port>/callback` is rejected as a redirect URI; only `127.0.0.1`/`[::1]` are allowed over plain http

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/client/redirect_match.go` (`ValidateRegisteredRedirectURI`, `isLoopbackHost`, `loopbackRedirectsMatch`) |
| Standard | RFC 8252 §7.3 / §8.3 (loopback IP literal RECOMMENDED; `localhost` NOT RECOMMENDED); RFC 9700 §2.1 |

## Summary
Registration allows plain `http` only when the host parses as a loopback IP address. A developer registering the usual SPA dev callback, `http://localhost:5173/callback` or `http://localhost:3000/callback` (which Auth0, Google and Cognito all accept), gets "redirect_uri must use https (http is only allowed for 127.0.0.1 and [::1])". The behaviour follows RFC 8252's recommendation, so this is a deliberate, defensible choice. It does conflict with the owner's goal that an app registered "like Auth0" just works, and it surprises developers during local development.

## Evidence
`internal/client/redirect_match.go:124-130`:
```go
case "http":
	// Loopback only. Plain http to a routable host would expose the
	// authorization code on the wire.
	if !isLoopbackHost(parsed.Hostname()) {
		return fmt.Errorf("redirect_uri must use https (http is only allowed for 127.0.0.1 and [::1])")
	}
```
`redirect_match.go:78-81` — `isLoopbackHost` uses `net.ParseIP`, so the name `localhost` is never loopback. The port-agnostic loopback match (`:54-76`) has the same restriction.

## Impact / failure scenario
A developer's first integration attempt from a local dev server fails at client registration. To work around it they must change their dev server to bind `127.0.0.1` and browse to that origin (CORS/cookies differ between `localhost` and `127.0.0.1`), or put TLS in front of localhost.

## Root cause
A strict reading of RFC 8252 §8.3 applied to every client type, including browser SPAs (for which RFC 8252, a native-apps BCP, is not the governing document).

## Recommended fix
Options, with trade-offs:
1. Accept `http://localhost[:port]` for `spa`/`traditional` clients only, treat it exactly like loopback (exact match, path must match), and show a warning in the console. Risk: `localhost` can resolve to a non-loopback address on misconfigured hosts (the reason for RFC 8252 §8.3); a browser-only dev flow makes this low-impact.
2. Keep rejecting it, but return an actionable error ("use http://127.0.0.1:<port>/… for local development") and document it in the client guide.
3. Gate option 1 behind a per-tenant "allow development redirect URIs" toggle that is off by default.

## Acceptance criteria
- [ ] The chosen option is implemented and documented; with option 1, `http://localhost:5173/cb` registers for a SPA and matches exactly at authorize.
- [ ] `http://localhost` stays rejected for `mobile` clients (RFC 8252 applies).

## Tests to add
- `ValidateRegisteredRedirectURI` table entries for `localhost` per client type.
- `MatchClientRedirectURI` test that `localhost` redirects are exact-matched (no port wildcard unless intended).

## Related
TEN-012 (origins), TEN-013 (DCR validation).

## Fix 2026-11-28
Option 1. `internal/client/redirect_match.go` `allowsPlainHTTP`: plain http is allowed for a loopback IP literal for every type, and for the exact host `localhost` for every type except `mobile` (RFC 8252 §8.3 keeps native apps on IP literals). A localhost redirect is matched exactly; the port-agnostic RFC 8252 §7.3 match stays IP-literal-only. The same rule applies to `cors_origin_uri` and to setup (TEN-026). Documented in `docs/features/clients.md`.

Tests: `TestValidateRegisteredRedirectURI_Localhost` (spa/traditional accept, mobile rejects, exact match at authorize, prefix look-alikes rejected).
