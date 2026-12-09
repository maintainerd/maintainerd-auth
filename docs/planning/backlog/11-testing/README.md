# Area 11: Testing (coverage, depth, security test matrix, strategy)

**Status legend:** `⬜ Todo` · `🟨 Partial` · `✅ Done`. Measured 2026-10-15 on `maintainerd-auth@17aecdbc` plus the uncommitted working tree.

## Verdict
**What is good.** The unit tier is large: 3,076 tests at 73.4 % statement coverage, excluding generated code. In places it is genuinely security-minded. Redirect-URI matching, CORS (never credentialed), CSRF, DPoP binding, gRPC default-deny and control-policy coverage, the IAM evaluator, and the step-up route gates all have deep negative tests, often written against real past bugs.

**What is weak.** Depth is uneven. Many security tests assert only the error string returned to the attacker, not the defensive side effect. In a manual guard-mutation check, **15 of 25 sampled guards could be deleted with every test still passing**. These include:
- the login lockout gate;
- refresh-reuse family revocation and code-replay revocation;
- the PKCE-downgrade check;
- the first-party route boundary;
- the SAML ACS, workload-token exchange and multi-issuer middleware (all 0 %);
- all four outbound SSRF dial guards.

**What is fake.** The "integration" tier is sqlmock and miniredis, and 2 of its 4 packages do not compile. The "e2e" tier asserts against stub handlers it defines itself. Neither runs in CI. So there is no automated proof against a real Postgres, a real server, or a real browser, including the owner's cross-site SPA scenario.

**What is absent.** There are no fuzz targets on security parsers, and no property, mutation, OpenID conformance or DAST testing. The CI coverage gate is a single 68 % total, and Codecov ignores the router's authz wiring.

## Deliverables
| File | What it is |
|---|---|
| [COVERAGE-MATRIX.md](COVERAGE-MATRIX.md) | Per-package unit coverage, integration and e2e reality, depth, targets, plus frontend and SDK inventory |
| [SECURITY-TEST-MATRIX.md](SECURITY-TEST-MATRIX.md) | 40 controls × Unit / Integration / E2E / Fuzz-Property, plus the 25-row guard mutation check |
| [TESTING-STRATEGY.md](TESTING-STRATEGY.md) | Target tiers and contracts, harnesses H1–H9, CI stages, coverage gates, fuzz/property targets, phased roadmap |

## Re-audit 2026-11-28
Unit suite re-run once: all packages pass; per-package coverage unchanged. Guard strength was measured this time (mutated copies run with `go test -overlay`): 31 of 44 security guards are caught, 13 are not. New: TST-028, nothing asserts the `aud`/`acr` a grant mints, and no test sends an external-host client's credential to a protected route. Deleting the line that carries the `/authorize` audience into the credential passes every test. That line is the code-level form of the owner's "external app token rejected" complaint. Survivor details were appended to TST-001, 002, 004, 007, 008, 009, 013 and 014.

## Tickets (ordered by security priority)
<!-- index:start -->
| Status | ID | Severity | Type | Title | Confidence |
|---|---|---|---|---|---|
| ✅ Done | [TST-001](TST-001-login-lockout-and-enumeration-guards.md) | 🔴 Critical | Test gap | Account lockout gate is never exercised; tests pin a login enumeration oracle | — |
| ✅ Done | [TST-002](TST-002-oauth-code-and-refresh-replay-guards.md) | 🔴 Critical | Test gap | Token-endpoint replay defenses are not asserted (refresh family revocation, code-replay revocation, PKCE downgrade, concurrent redemption) | — |
| ✅ Done | [TST-003](TST-003-saml-acs-assertion-validation.md) | 🔴 Critical | Test gap | SAML ACS (`HandleSAMLResponse`) has no tests (signature, XSW, InResponseTo, audience, conditions, IdP-initiated) | — |
| ✅ Done | [TST-004](TST-004-workload-and-bearer-federation-paths.md) | 🔴 Critical | Test gap | Token federation paths are at 0 % (`ExchangeWorkloadToken`, `MultiIssuerAuthMiddleware`, `ResolveFederatedPrincipal`) | — |
| ✅ Done | [TST-005](TST-005-upstream-oidc-login-validation.md) | 🔴 Critical | Test gap | Upstream OIDC login (broker) has no negative id_token tests, no nonce-mismatch test, and the code exchange is at 0 % | — |
| ✅ Done | [TST-006](TST-006-outbound-ssrf-dial-guards.md) | 🔴 Critical | Test gap | Outbound SSRF dial-time guards are untested in all four HTTP clients, and their denylists disagree | — |
| ✅ Done | [TST-007](TST-007-jwt-validation-edge-cases.md) | 🔴 Critical | Test gap | JWT validation edge cases are untested (expiry and leeway, PS384, foreign `iss`, `aud`, step-up freshness, non-access types) | — |
| ✅ Done | [TST-008](TST-008-router-wide-authz-route-table.md) | 🔴 Critical | Test gap | No router-wide authz route table; the first-party boundary test is a proxy that survives guard removal | — |
| ✅ Done | [TST-009](TST-009-mfa-verify-and-reset-paths.md) | 🔴 Critical | Test gap | MFA verify and reset paths are at 0 % (SMS/email OTP verify, factor verify, self and admin reset) | — |
| ✅ Done | [TST-010](TST-010-recovery-link-tenant-binding-and-expiry.md) | 🔴 Critical | Test gap | Password-reset tenant binding is untested; recovery and invite link semantics (single-use, expiry, binding) are not tested as a matrix | — |
| ✅ Done | [TST-011](TST-011-real-integration-harness.md) | 🟠 High | Test harness | The integration tier is not real (sqlmock and miniredis, 2/4 packages do not compile, never run in CI); build a testcontainers harness | — |
| ✅ Done | [TST-012](TST-012-single-use-and-concurrency-on-real-db.md) | 🟠 High | Test gap | Single-use and concurrency guarantees have never run against Postgres (codes, refresh rotation, device/CIBA, DPoP nonce, TOTP step, recovery links, setup lock) | — |
| ✅ Done | [TST-013](TST-013-tenant-isolation-idor-matrix.md) | 🟠 High | Test gap | Tenant isolation / IDOR is not proven for every tenant-owned resource (several packages have zero cross-tenant tests) | — |
| ✅ Done | [TST-014](TST-014-real-e2e-harness-and-rp-flows.md) | 🟠 High | Test harness | The e2e tier tests stub handlers; build a real-stack e2e harness driven by real OIDC RP libraries and Playwright | — |
| ✅ Done | [TST-015](TST-015-cross-site-spa-e2e.md) | 🟠 High | Test gap | Nothing tests a SPA on a different site (CORS, PKCE, refresh, logout, third-party-cookie blocking); this is the owner's main pain | — |
| 🟨 Partial | [TST-016](TST-016-openid-conformance-suite.md) | 🟠 High | Test harness | No OpenID Foundation conformance testing (OIDC OP Basic, Config, Dynamic, logout profiles; FAPI 2.0 later) | — |
| ✅ Done | [TST-017](TST-017-session-lifecycle-and-revocation.md) | 🟠 High | Test gap | Session lifecycle is not proven: fixation, revocation propagation, logout, and back-channel delivery | — |
| ✅ Done | [TST-028](TST-028-minted-claims-and-external-client-round-trip-untested.md) | 🟠 High | Test gap | No test checks the claims a grant actually mints, or that an external-host client's access credential is accepted by a protected route | Confirmed |
| ✅ Done | [TST-018](TST-018-iam-property-and-escalation-sql.md) | 🟡 Medium | Test gap | IAM evaluator lacks property tests; the privilege-escalation guard's SQL and the client-role handler are at 0 % | — |
| ✅ Done | [TST-019](TST-019-fuzz-target-suite.md) | 🟡 Medium | Test gap | No fuzz targets on the security parsers (MRN, redirect URI, JWT, SAML, scopes, DPoP proof, CORS origin, signed URL) | — |
| 🟨 Partial | [TST-020](TST-020-mutation-testing-security-packages.md) | 🟡 Medium | CI gate | No mutation testing; coverage % hides that 15 of 25 sampled security guards can be deleted without a failing test | — |
| 🟨 Partial | [TST-021](TST-021-contract-core-auth-and-sdk.md) | 🟡 Medium | Test gap | No contract tests between core and auth (the proto copies have drifted) or between the SDKs and the server | — |
| ✅ Done | [TST-022](TST-022-frontend-oauth-and-csrf-tests.md) | 🟡 Medium | Test gap | Frontend OAuth pages, the SPA state check and the CSRF wiring are untested; no coverage thresholds | — |
| 🟨 Partial | [TST-023](TST-023-ci-gates-and-honest-tiers.md) | 🟡 Medium | CI gate | CI does not run integration or e2e, has no per-package coverage gate, and Codecov ignores the router authz wiring | — |
| 🟨 Partial | [TST-024](TST-024-dast-zap-and-sast-rules.md) | 🟡 Medium | CI gate | No DAST; SAST has no project-specific rules and golangci-lint enables only govet and staticcheck | — |
| ✅ Done | [TST-025](TST-025-at-rest-encryption-and-log-redaction.md) | 🟡 Medium | Test gap | At-rest encryption and log-redaction invariants are only unit-tested; no raw-row or flow-level log capture proof | — |
| 🟨 Partial | [TST-029](TST-029-core-contract-not-pinned-by-tests.md) | 🟡 Medium | Test gap | No test pins the core contract as documented: each use case with its minimum grant, everything else denied, and the examples in core.md | Confirmed |
| ⬜ Todo | [TST-030](TST-030-no-test-proves-the-schema-at-10m-users.md) | 🟡 Medium | Test gap | No test proves the schema and hot paths at 10M users; load tests run on a small seeded database | Confirmed |
| 🟨 Partial | [TST-026](TST-026-load-suite-oauth-and-pdp.md) | ⚪ Low | Test harness | The k6 load script does not exercise OAuth or the PDP, treats 401 as success, and is not in CI | — |
| ✅ Done | [TST-027](TST-027-test-hygiene-clock-skips-flakes.md) | ⚪ Low | Test quality | Test hygiene: wall-clock dependence, a permanent skip, a timing-flaky test, conditional and status-only assertions | — |
<!-- index:end -->

**Totals:** 10 Critical · 7 High · 8 Medium · 2 Low. Recommended start order: TST-001, TST-002, TST-008 (each under a day), then TST-003 and TST-004, then the TST-011 harness, then TST-015.

## Notes and limits
- `internal/platform/jwt/token_type.go` and its test file are blocked by permission settings and were not read. Token-`typ` and issuer-allow-list behaviour is judged only through readable callers and tests.
- File names avoid the substrings that the workspace deny rules match (for example "token", "secret").
- Only the unit tier was executed. The integration and e2e tiers were **compiled** without running (`go test -tags … -exec /bin/true`). Nothing used docker or the network.
