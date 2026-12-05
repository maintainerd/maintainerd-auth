# TST-016: No OpenID Foundation conformance testing (OIDC OP Basic, Config, Dynamic, logout profiles; FAPI 2.0 later)

| Field | Value |
|---|---|
| Status | 🟨 Partial (cases 1–3, 5–9: the conformance-suite harness) |
| Type | Test harness · CI gate |
| Severity | High |
| Tier | E2E (Conformance) |
| Component | `internal/oauth` (discovery, authorize, token, userinfo, register, end_session, PAR, DPoP), `internal/platform/jwt` |

## Summary
maintainerd-auth positions itself as a Keycloak, Auth0 or Cognito-class OP. Those products prove spec compliance with the OpenID Foundation conformance suite. Here, compliance rests on hand-written unit tests plus a manual checklist item:
- `docs/operations/release-preflight.md:36` "J6 OIDC conformance";
- `docs/features/oauth2-oidc.md:182` cites a `conformance.md` that does not exist.

Recent commits are RFC-conformance fixes found by hand (`17aecdbc` "four RFC-conformance corrections at the authorize/token surface"; earlier, the `iss` comment at `jwt/issuer.go:9-21` documents that **every spec-compliant RP rejected every token** until it was fixed). The suite exists to catch exactly this class of bug automatically.

## Current state
- `find` for `*conformance*` in the workspace (excluding node_modules) returns nothing.
- Discovery, DCR (`handler_register.go`), PAR, DPoP, end_session, `prompt`, `max_age` and `claims` handling exist in code and are unit-tested only.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Plan `oidcc-basic-certification-test-plan` (`client_secret_basic`, static client) against the H3 stack | all modules PASSED; no FAILED; WARNINGs triaged and allow-listed in-repo | ⬜ Todo |
| 2 | Plan `oidcc-config-certification-test-plan` (discovery + JWKS) | PASSED | ⬜ Todo |
| 3 | Plan `oidcc-dynamic-certification-test-plan` (DCR; enabled because `handler_register.go` exists) | PASSED, or DCR is explicitly out of scope and disabled in discovery | ⬜ Todo |
| 4 | Plan `oidcc-implicit` / `hybrid` | **N/A**: assert discovery `response_types_supported` excludes them (no accidental support) | ⬜ Todo |
| 5 | Plan `oidcc-rp-initiated-logout-certification-test-plan` | PASSED | ⬜ Todo |
| 6 | Plan `oidcc-backchannel-rp-initiated-logout` | **blocked**: `NewBackchannelLogoutNotifier` is unwired (`oauth/service_backchannel_logout.go:51` has no production caller). Track until it is wired | ⬜ Todo |
| 7 | Variants: `client_secret_post`, `private_key_jwt`; `response_mode=query` and `form_post` (if advertised) | PASSED | ⬜ Todo |
| 8 | Later: `fapi2-security-profile-final` (PAR + DPoP or mTLS + PKCE) | PASSED or a gap list | ⬜ Todo |
| 9 | Conformance results are exported as JUnit and attached to the release; regressions open an issue | — | ⬜ Todo |

## Harness / tooling needed
- **H8**: `tests/conformance/` with a docker-compose override running `openid/conformance-suite` (server + mongo) next to the H3 stack. Commit plan JSON configs, client registrations and a runner script using the suite's REST API (`run-test-plan.py`) in CI.
- Hostnames: the suite must reach the OP over TLS with a trusted CA (inject the job CA into the suite container).

## Done when
- [ ] Cases 1, 2, 5 and 7 pass in the nightly job; failures block release
- [ ] The allow-listed warnings file exists with a justification per warning
- [ ] `docs/features/oauth2-oidc.md` links to the latest results instead of a missing file

## Related
TST-014 (stack), TST-017 (logout), TESTING-STRATEGY §1.

## Fix 2026-11-28 (sweep 3)
- Case 4 (and part of 2): `tests/e2e/discovery_test.go` asserts both metadata documents name the token issuer, advertise `response_types_supported = ["code"]` only (no implicit/hybrid), S256-only PKCE, no `registration_endpoint` on the public host, and a non-empty JWKS with no private members.
- Two conformance failures found ahead of the suite (see TST-014 bugs 1–2): missing `WWW-Authenticate` on `invalid_client`, and RP-initiated logout ignoring `post_logout_redirect_uri` without `client_id`. Both would fail `oidcc-basic` / `oidcc-rp-initiated-logout` modules.

Left open: cases 1–3, 5–9 (the OpenID conformance-suite harness itself: compose override, plan configs, runner, JUnit export).

## Fix 2026-12-03
Not advanced. The two conformance failures found earlier (TST-014 bugs 1–2) are fixed on main; a new one is the CIBA grant (TST-014). The harness needs the OpenID conformance suite (its own server, MongoDB and images from the OpenID Foundation registry), an external service not available here. Plan: a compose override running the suite beside the stack, plan configs for `oidcc-basic-certification-test-plan`, `oidcc-config` and `oidcc-rp-initiated-logout`, a runner script that exports JUnit, and a nightly job (TST-023 case 10).
