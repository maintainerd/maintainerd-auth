# IAM-022: The outbound OIDC discovery/JWKS client misses some internal address ranges, reads unbounded bodies, and accepts plain-http jwks_uri

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (re-audit 2026-11-28): code trace — the deny-list (`internal/federation/http_client.go:27-41`) has `::1/128` but not `::/128`, `::/96`, `64:ff9b::/96` or `192.0.0.0/24`; go-oidc v3.20.0 reads bodies with uncapped `io.ReadAll` (`oidc.go:312`, `jwks.go:301`). The `::`-reaches-localhost and large-body behaviours were not run. |
| Mode | Both |
| Component | `internal/federation/http_client.go`, `internal/federation/service_workload_exchange.go`, go-oidc v3.20.0 |
| Standard | OWASP ASVS 4.0.3 V12.6.1 (SSRF allow-list); OWASP SSRF Prevention Cheat Sheet; RFC 8414 §2 |

## Summary
The federation HTTP client is well built in most respects: it resolves and pins IPs (defeating DNS rebinding), re-checks on redirects, uses timeouts, and the probe error no longer echoes response bodies. A few gaps remain:
- The deny-list omits `::/128` (on Linux, connecting to `::` reaches the local host), NAT64 `64:ff9b::/96`, and IPv4-compatible `::/96` and `192.0.0.0/24`.
- go-oidc reads discovery and JWKS bodies with `io.ReadAll`, with no size cap.
- The issuer must be https, but the `jwks_uri` from discovery is fetched with whatever scheme it advertises.

## Evidence
`internal/federation/http_client.go:36-50`
```go
var federationRestrictedCIDRs = []string{
    "0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
    "172.16.0.0/12", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4",
    "::1/128", "fc00::/7", "fe80::/10",
}
```
go-oidc v3.20.0 `oidc.go:312` and `jwks.go:301`: `body, err := io.ReadAll(resp.Body)`. Only the 15s client timeout bounds it (`http_client.go:21-24`). `httpsURLRule` covers only `issuer_url` (`validation_workload_identity_federation.go:18-28`). Discovery is reached from create/update (`service_workload_identity_federation.go:312, 377`) by any tenant admin with `workload-identity-federation:create`, and from the unauthenticated exchange for issuers that already have a federation.

## Impact / failure scenario
Blind SSRF to local services (TLS handshake to any port, with reachability inferable from timing and errors). Memory pressure from a hostile issuer serving huge bodies. A JWKS fetched over http can be spoofed on-path, which would allow minting tenant tokens from forged subject tokens.

## Root cause
The CIDR list was copied from the idp package without IPv6 special ranges, and go-oidc's defaults were trusted for body handling.

## Recommended fix
- Use `netip.Addr` checks: `IsLoopback`, `IsUnspecified`, `IsPrivate`, `IsLinkLocal*`, `IsMulticast`, plus explicit NAT64, 6to4 and IPv4-mapped normalisation (`Unmap()`).
- Wrap the transport's response body in `http.MaxBytesReader`-style limiting (for example 1 MB) in `federationValidatedTransport.RoundTrip`.
- After discovery, require `provider.Endpoint`/`jwks_uri` to be https, or fetch keys through the same validated client with a scheme check.
- Share one hardened client between federation and idp.

## Acceptance criteria
- [ ] `::`, `::ffff:127.0.0.1` and `64:ff9b::7f00:1` are refused.
- [ ] Bodies over the cap fail fast.
- [ ] An http `jwks_uri` is refused.

## Tests to add
- `http_client_test.go`: table of IPv6 special addresses. Oversized body → error.
- Discovery test with an http `jwks_uri` → probe failure.

## Related
Area 06 (idp package uses the mirrored client), area 07 (platform HTTP hardening).

## Re-audit 2026-11-28 (area 05)
Same root cause seen more widely: there are three separate outbound SSRF guards with three different block-lists. `internal/federation/http_client.go:27-41` (CIDR list, no NAT64), `internal/webhook/security_url.go` `isUnsafeWebhookIP` + `extraBlockedNets` (uses `net.IP` helpers, has NAT64 and `192.0.0.0/24`), and `internal/oauth/client_jwks.go` (its own copy). The federation client also clones `http.DefaultTransport`, so `Proxy: ProxyFromEnvironment` stays on and an `HTTPS_PROXY` would move the real target check to the proxy. Fix direction: one shared dialer/list in `internal/platform/security` used by all three, keeping each caller's timeout and redirect policy.

## Fix 2026-11-28
- New `security.IsDisallowedOutboundIP` (`internal/platform/security/outbound.go`) is the one block-list for every server-side fetch of a caller-chosen URL. It unmaps `::ffff:a.b.c.d`, uses the `net.IP` helpers (loopback, private, unspecified incl. `::`, link-local, multicast) and adds `0/8`, `100.64/10`, `192.0.0/24`, `198.18/15`, `240/4`, `::/96` (IPv4-compatible), NAT64 `64:ff9b::/96` and `64:ff9b:1::/48`, Teredo `2001::/32`, 6to4 `2002::/16`, site-local `fec0::/10`.
- Callers: webhook delivery and URL validation (replaces `isUnsafeWebhookIP`/`extraBlockedNets`), federation dial + RoundTrip (replaces `federationRestrictedCIDRs`), client `jwks_uri` dial (replaces `clientJWKSRestrictedCIDRs`; loopback is still allowed there because `validateClientJWKSURI` permits an http loopback jwks_uri for local dev), and IdP (replaces `restrictedCIDRs`).
- Federation, client-JWKS and IdP transports now set `Proxy = nil` (they cloned `http.DefaultTransport`, which honours `HTTPS_PROXY`, so the proxy would have been dialled instead of the validated IP). Webhook already had no proxy.
- Federation transport caps response bodies at 1 MiB (`http.MaxBytesReader`) and refuses any non-https request, which covers an http `jwks_uri` from discovery.
- Tests: `TestIsDisallowedOutboundIP` (moved from webhook's `TestIsUnsafeWebhookIP`, new IPv6/0/8/240/4 rows failed on the old webhook check), `TestFederationDialRefusesSpecialIPv6`, `TestFederationClientIgnoresProxyEnvironment`, `TestFederationTransportRefusesHTTP` (all failed before, overlay), `TestFederationTransportCapsBody`, `TestClientJWKSDialRefusesSpecialIPv6`, `TestClientJWKSClientIgnoresProxyEnvironment` (failed before).

---
