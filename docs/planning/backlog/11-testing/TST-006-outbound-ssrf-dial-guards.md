# TST-006: Outbound SSRF dial-time guards are untested in all four HTTP clients, and their denylists disagree

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap · Test harness |
| Severity | Critical |
| Tier | Unit · Fuzz |
| Component | `internal/webhook/deliver_client.go`, `internal/oauth/client_jwks.go`, `internal/idp/http_client.go`, `internal/federation/http_client.go`, `internal/oauth/service_backchannel_logout.go`, `internal/platform/security/security.go` |

## Summary
The server makes outbound requests to URLs that tenants or operators control: webhooks, client `jwks_uri` (fetched by the **unauthenticated** token endpoint for `private_key_jwt`), upstream IdP discovery/JWKS/token/userinfo, and workload-federation discovery.

Each client has its own copy of a "resolve once, reject restricted IPs, dial the pinned IP" transport. That dial-time check is the **authoritative** defense against DNS rebinding and against redirects to 169.254.169.254, and **none of the four copies is executed by any test**. The registration-time URL validators are tested, but they cannot stop rebinding by design.

The four copies also disagree on what is restricted:
- the JWKS client intentionally allows loopback (`client_jwks.go:38-44`);
- the IdP and federation clients block `127.0.0.0/8` and `::1`;
- the webhook client uses `net.IP` predicates plus `extraBlockedNets`.

## Current state
- `go tool cover -func`, all 0.0%: `webhook/deliver_client.go:44 pinnedSafeDialContext`, `oauth/client_jwks.go:63 clientJWKSResolveAndValidate`, `:139 fetchClientJWKS`, `idp/http_client.go:65 resolveAndValidate`, `federation/http_client.go:52 federationIsRestricted`, `:65 federationResolveAndValidate`, `:101 RoundTrip`, `oauth/service_backchannel_logout.go:165 isDeliverableLogoutURI`.
- The IdP tests replace the client wholesale (`idpHTTPClientFactory = server.Client`, `idp/service_federation_test.go:1746-1801`), so the guard is bypassed by construction.
- Tested today:
  - `webhook/security_url_test.go:26-100` (URL validation; IP table including CGNAT, NAT64 and 198.18/15);
  - `oauth/client_assertion_security_test.go:115-139` (`validateClientJWKSURI` literal checks).
- `client_assertion_security_test.go:119` **asserts that `http://localhost:9000/jwks.json` is allowed**. Together with loopback being omitted from `clientJWKSRestrictedCIDRs`, a registered client can make the token endpoint issue GETs to `127.0.0.1:<any port>` in production. That includes the internal API on 8080. The decision should be explicit and environment-gated, and pinned by a test.
- `NewBackchannelLogoutNotifier` is not constructed anywhere outside its own file, so back-channel delivery is currently unwired. Its URI check is scheme-only (no IP or rebinding guard).

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Shared table across **all four** dialers: `127.0.0.1`, `::1`, `10/8`, `172.16/12`, `192.168/16`, `169.254.169.254`, `100.64/10`, `0.0.0.0`, `::`, `fc00::/7`, `fe80::/10`, `::ffff:127.0.0.1`, `::ffff:169.254.169.254`, `64:ff9b::a9fe:a9fe`, `224.0.0.1`, `240.0.0.1`, `198.18.0.1` | each dialer refuses before connecting (fake resolver; the dialer is never invoked) | ⬜ Todo |
| 2 | DNS rebinding: the resolver returns a public IP for validation and a private IP on the second lookup | the connection goes to the **pinned first** answer; no second lookup happens | ⬜ Todo |
| 3 | Multi-answer DNS: `[93.184.216.34, 10.0.0.1]` | refused (any unsafe answer refuses) | ⬜ Todo |
| 4 | Redirect hop: a public https URL replies 302 → `http://169.254.169.254/latest/meta-data` | refused on the hop (webhook `CheckRedirect`, JWKS `CheckRedirect`) | ⬜ Todo |
| 5 | Redirect chain longer than the limit, or https→http downgrade | refused | ⬜ Todo |
| 6 | Decimal, octal and hex IP host forms (`http://2130706433/`, `http://0x7f.1/`, `http://017700000001/`) at registration **and** dial | refused | ⬜ Todo |
| 7 | JWKS loopback policy: `APP_ENV=production` + `jwks_uri=http://127.0.0.1:8080/…` | **decide and pin**: refused in production; allowed only in development | ⬜ Todo |
| 8 | Response-size and timeout limits: a slow-loris or 100 MB body from a JWKS, discovery or webhook target | aborted at the limit; no unbounded read | ⬜ Todo |
| 9 | Error opacity: a dial refusal surfaces to the API caller as a generic error, without the resolved IP or port state (no port-scan oracle) | message equality | ⬜ Todo |
| 10 | Parity test: the four restricted sets compared programmatically | they differ only in documented, intentional entries | ⬜ Todo |
| 11 | `isDeliverableLogoutURI`: https public is accepted; http non-loopback, `file:`, `javascript:` and a missing host are refused. When the notifier is wired, delivery must go through a pinned dialer | — | ⬜ Todo |
| 12 | Fuzz `FuzzSafeDial`: random host strings through the URL parser and the restricted check | never dials a restricted IP; no panic | ⬜ Todo |

## Harness / tooling needed
- **H7**: extract one `internal/platform/safedial` package with an injectable `Resolver` and `Dialer`. Point all four clients at it (a refactor; coordinate with the platform area). Until then, add package-level `var lookupIPAddr = net.DefaultResolver.LookupIPAddr` seams to each copy.
- A local `httptest` server for the redirect cases; a fake resolver mapping names to IPs.

## Done when
- [ ] Each dial-time guard is ≥ 95 % covered by the shared table
- [ ] The loopback policy for `jwks_uri` is an explicit, environment-gated, tested decision
- [ ] There is one denylist definition, or a parity test that fails on drift

## Related
SECURITY-TEST-MATRIX row 33; guard-mutation rows 18–19; TST-019.

## Fix 2026-11-28
Tests only. Each of the four dial-time guards now runs under a test, with literal addresses and `localhost`, a 300 ms context, and an assert on the guard's own error text. A deleted guard therefore shows up as a dial or timeout error instead of the refusal.
- `internal/webhook/deliver_client_dial_test.go` `TestPinnedSafeDialContext_RefusesRestrictedAddresses`
- `internal/oauth/client_jwks_dial_test.go` `TestClientJWKSResolveAndValidate_RefusesRestrictedAddresses` (loopback is excluded on purpose; it is allowed for local-dev jwks_uri)
- `internal/idp/http_client_dial_test.go` `TestResolveAndValidate_RefusesRestrictedAddresses`
- `internal/federation/http_client_dial_test.go` `TestFederationResolveAndValidate_RefusesRestrictedAddresses`

Covered: 127.0.0.1, ::1, 0.0.0.0, localhost, 10/8, 172.16/12, 192.168/16, 100.64/10, 169.254.169.254, `::ffff:169.254.169.254`, `::ffff:127.0.0.1`, fe80::1, fc00::1, 224.0.0.1. Each list is limited to what that client blocks today.

**Real bug found (not fixed; tests-only pass):** the IdP and federation dial guards do not block the IPv6 unspecified address `::`. On Linux, connecting to `[::]:port` reaches the local host. A probe test (not committed) did this: listen on `[::1]:0`, then call `federationResolveAndValidate(ctx, "tcp", "[::]:<port>")`. It CONNECTED through the guard, which is a loopback SSRF bypass. `restrictedCIDRs` (`idp/http_client.go`) and `federationRestrictedCIDRs` (`federation/http_client.go`) have `0.0.0.0/8` and `::1/128` but no `::/128`. The webhook guard is not affected (`ip.IsUnspecified()`). For JWKS, loopback is allowed by design anyway. Fix: add `"::/128"` to both lists (better: share one predicate, case 10). Then add `"[::]:80"` to the two dial tables. The committed tables deliberately omit `[::]` so the suite stays green until the fix.

Left open (Partial): cases 2–5 (rebinding / multi-answer DNS need a resolver seam; redirect hops), 6, 7 (JWKS loopback in production is an owner decision), 8–12.

**Lead review 2026-11-28:** the `::` gap reported by the test pass is already closed on main by IAM-022 (85935d03): idp, federation, webhook and client JWKS all dial through `security.IsDisallowedOutboundIP`, which blocks unspecified addresses and `::/96`. The test worktree predated that commit.

## Fix 2026-11-28
Not advanced this pass.

## Fix 2026-11-28 (sweep 3)
Tests only. Case 12 / TST-019 case 12: `internal/platform/security/outbound_fuzz_test.go` `FuzzSafeDial` fuzzes the one outbound predicate every dialer uses (`IsDisallowedOutboundIP`) against an independent net/netip oracle (loopback, private, unspecified, link-local, multicast, CGNAT, 192.0.0/24, 198.18/15, 240/4, `::/96`, NAT64 both prefixes, Teredo, 6to4, site-local, ULA), in IPv4, IPv4-mapped and IPv6 forms. 20 s run clean.

Left open: cases 2–5 (DNS rebinding / multi-answer, redirect hops: need a resolver seam), 6, 7 (JWKS loopback in production: owner), 8–11.

## Fix 2026-12-03
Not advanced. Cases 2–5 (DNS rebinding, multi-answer, redirect hops) need a resolver seam in the dialer, which is production code and out of scope for a tests-only pass; 6–7 are owner decisions (JWKS loopback in production); 8–11 become unit tests on the existing dialers once the seam exists.

## Fix 2026-12-04
Test seam: each dialer's DNS lookup now goes through a package var (`webhook.lookupIPAddr`, `idp.lookupIPAddr`, `federation.lookupIPAddr`, `oauth.clientJWKSLookupIPAddr`), as the ticket's harness section asked. A cancelled context makes the final dial fail at once with the dialed address in the error, so the tests see where a dial would go without sending a packet.
- Cases 2–3 (rebinding, multi-answer): `webhook` `TestPinnedSafeDialContext_DNSRebinding`, `idp` `TestResolveAndValidate_DNSRebinding`, `federation` `TestFederationResolveAndValidate_DNSRebinding`, `oauth` `TestClientJWKSResolveAndValidate_DNSRebinding`: one lookup, the validated answer is the one dialed, the rebinding answer (169.254.169.254) is never seen; any unsafe answer (first, last, IPv4-mapped, NAT64) refuses.
- Cases 4–5 (redirect hops, downgrade, chain limit): `TestSafeDeliveryClient_Redirects`, `TestClientJWKSHTTPClient_Redirects`; IdP hop re-check through `idpValidatedTransport`; federation refuses a non-https hop before any lookup.
- Case 6 (numeric host forms at dial): `TestPinnedSafeDialContext_NumericHostForms` (`2130706433`, `0x7f.1`, `017700000001`, `0x7f000001`, `127.1` against a live loopback listener: never connects).
- Case 8: `TestFetchClientJWKS_BodyLimit` (4 MiB jwks_uri body refused at the 512 KiB cap, not cached).
- Case 9: `TestTestConnection_RefusalIsOpaque`, plus the federation subtests assert the refusal never echoes an address.
- Case 10: `tests/arch/outbound_dial_test.go` `TestOutboundDialGuards_ShareOneDenylist`: the four guards must call `security.IsDisallowedOutboundIP`, every installed `DialContext` must be one of them, raw `DialContext` calls only inside a guard (allow-list: SMTP, grpctest bufconn).
- Case 11: `TestIsDeliverableLogoutURI` (table), `TestBackchannelLogoutNotifier_DialsThroughTheGuard` (the wired notifier uses the guarded dialer, no proxy, no redirects; a logout host resolving to metadata is refused).

**Bugs found and fixed** (commit `fix(ssrf): cap webhook redirect hops and stop echoing resolved internal IPs`):
- `internal/webhook/deliver_client.go:37` `SafeDeliveryClient.CheckRedirect`: a custom CheckRedirect replaces net/http's 10-hop default, so webhook redirects were unbounded (a loop ran until the delivery timeout). Limit restated. The test failed before.
- `internal/idp/http_client.go:69,111` and `internal/federation/http_client.go:60,101`: the refusal said "<host> resolves to restricted address 10.x.y.z"; `POST /identity_providers/test` returns it verbatim, so an admin could map internal DNS names to addresses. The address is dropped. `TestTestConnection_RefusalIsOpaque` failed before.

**New findings (not fixed):**
- `internal/platform/email/smtp.go:109-114`: the tenant-configured SMTP host is dialed with a plain `net.Dialer`, no outbound IP guard. A tenant admin can point SMTP at internal addresses (incl. 169.254.169.254). Internal relays are a legitimate setup, so guarding it is an owner decision; pinned in the arch allow-list.
- `internal/idp/service_federation.go:717,750` `TestConnection` decodes the discovery and JWKS documents without a size cap (`json.NewDecoder(resp.Body)`); the IdP client has a 30 s timeout but no body limit on this path.
- Case 7 unchanged: JWKS (and the back-channel logout dialer, which reuses it) allows loopback in every environment.

**Tests:** unit `go test -p 1 ./internal/webhook ./internal/idp ./internal/federation ./internal/oauth ./tests/arch`.

**DB:** none

## Fix 2026-12-05
Case 8 closed.
- Body caps: `internal/idp/service_federation.go` `TestConnection` now reads discovery and JWKS through `http.MaxBytesReader` at `maxUpstreamResponseBytes` (1 MiB), the cap every other IdP upstream read uses (the finding from 2026-12-04); `TestFederationService_TestConnection_CapsBodies` (under the cap passes; an oversized discovery or JWKS document fails its check "too large"). The JWKS and federation caps were already tested.
- Slow-loris/timeouts, each with the production client and only the dial (and TLS name) pointed at a local server that dribbles headers or body: `TestFetchClientJWKS_SlowLorisTimesOut` (the real 5 s `clientJWKSTimeout`, headers and body), `TestDoDeliveryRequest_SlowLorisTimesOut` (webhook: dribbled headers end at the delivery deadline with `context.DeadlineExceeded`; a dribbled body is closed unread and does not hold the worker), `TestIDPHTTPClient_SlowLorisTimesOut` and `TestFederationHTTPClient_SlowLorisTimesOut` (pin the 30 s / 15 s `Client.Timeout`, then exercise headers and body with it shortened).
Left: case 7 (owner decision), SMTP dial guard (owner decision, pinned in the arch allow-list).

**Tests:** unit `GOMAXPROCS=2 go test -p 1 -count=1 ./internal/oauth`, `./internal/webhook`, `./internal/idp`, `./internal/federation`.

**DB:** none

## Fix 2026-12-05
Case 7 settled by owner decision D4 (one outbound policy). The client jwks_uri dialer no longer has a standing loopback exception: loopback is refused in production unless the operator lists it in `OUTBOUND_ALLOWED_CIDRS` / `OUTBOUND_ALLOWED_HOSTS`; development opens loopback. The same policy now covers webhooks, IdP, federation, client JWKS, SMTP and SMS. New leaf package `internal/platform/outbound` (parse + metadata list, installed by `config.Init`, invalid entries fail boot, any range or host covering a cloud metadata address fails boot); `security.IsDisallowedOutbound(host, ip)` applies it; `security.DialOutbound` is the shared pinned resolve-check-dial used by SMTP and SMS. The arch rule `TestOutboundDialGuards_ShareOneDenylist` now lists the new guards and SMTP left its raw-dial allow-list.

**Tests:** `internal/platform/outbound` TestParse / TestPolicyOpens / TestConfigure (valid, invalid, metadata refused); `internal/platform/security` TestIsDisallowedOutbound_DeploymentPolicy, TestIsDisallowedOutbound_DevelopmentOpensLoopbackOnly, TestDialOutbound (allow-listed host dials, unlisted refused, multi-answer, literal, metadata never); `internal/platform/email` TestSMTPProvider_OutboundPolicy (refused, allowed, metadata); `internal/oauth` TestClientJWKSResolveAndValidate_LoopbackFollowsTheOutboundPolicy (case 7); `tests/arch` TestOutboundDialGuards_ShareOneDenylist.

**DB:** none
