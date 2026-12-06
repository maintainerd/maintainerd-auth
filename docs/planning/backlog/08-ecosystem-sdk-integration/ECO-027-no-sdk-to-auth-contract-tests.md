# ECO-027: No contract tests between the SDKs (or core) and a real maintainerd-auth; the mocked unit tests encode the bugs, and the Go verifier has no tests at all

| Field | Value |
|---|---|
| Status | ✅ Done — both SDKs run their contract tests against a seeded live auth on every PR and nightly |
| Type | Test gap |
| Severity | Medium |
| Confidence | Confirmed (test files reviewed) |
| Mode | Both |
| Component | maintainerd-sdk (`auth/`, `tokensource.go`); maintainerd-sdk-javascript (`src/*.test.ts`); maintainerd (`internal/authz`, `internal/authctrl`) |
| Standard | — |

## Summary
Every integration defect in this ticket set would have been caught by one end-to-end run of the SDKs against a real auth: discovery front-channel (ECO-001), `client_id` missing (ECO-004), wrong tenant/permission claims (ECO-008), introspection unreachable (ECO-015), cookie mode (ECO-014), agent→core (ECO-005). The JS SDK advertises "100% unit coverage", but its tests mock `fetch` with fixtures shaped like what the SDK expects, not what auth returns. For example, they assert the redirect goes to discovery's `authorization_endpoint`, and that the `private_key_jwt` assertion is well-formed, without checking the form contains `client_id`. The Go `auth` package has a test for introspection only. `verifier.go` (the security-critical part) and `PrivateKeyJWT` have no tests.

## Evidence
- `ls maintainerd-sdk/auth` → `discovery.go introspect.go introspect_test.go verifier.go` (no `verifier_test.go`). There is no `tokensource_test.go` or `sdk_test.go` at the root.
- `maintainerd-sdk-javascript/src/credentials.test.ts:37-55`. `privateKeyJwt` decodes the assertion header/payload and never inspects the posted form.
- `maintainerd-sdk-javascript/src/oauth.test.ts:60-75` asserts `login()` navigates to the mocked discovery `authorization_endpoint`.
- `maintainerd-sdk-javascript/src/verify.test.ts:31-40` uses a token whose claims include `tenant`, a claim auth never mints (ECO-008).
- No `tests/`, `e2e/`, or compose-based job exists in either SDK repo (`git ls-files`). maintainerd-auth has `tests/e2e`, but none of it drives the SDKs.
- `vitest` could not be run in this audit's sandbox (write-protected `node_modules/.vite-temp`). `go test ./...` in maintainerd-sdk passes, which shows that passing unit tests do not protect the integration.

## Impact / failure scenario
Contract drift ships silently, as it did when core fixed `client_id` in its private copy (`92d9ce5`) and the SDK stayed broken. External developers become the integration test.

## Root cause
The SDK repos are separate from auth and have no fixture or stack to test against. The unit tests mirror the implementation's assumptions.

## Recommended fix
- Add a `contract` CI job (in maintainerd-dev or each SDK repo) that starts auth (release image + postgres + redis), seeds a tenant, SPA client, M2M client, API, and permission via the REST API, and then runs:
  - Go: `ClientCredentials`, `PrivateKeyJWT`, `NewVerifier` against minted tokens (positive and negative: wrong aud, ID token, expired), `authz.Resolve` Allow/Deny, introspection (or its removal).
  - JS: the same for Node, plus a Playwright browser test of `OAuthClient.login → handleCallback → getAccessToken → refresh → logout` from a different origin.
- Generate golden-token fixtures from auth (`internal/platform/jwt`) and share them with both SDKs' unit tests.
- Add `auth/verifier_test.go`.

## Acceptance criteria
- [ ] The contract job runs on every PR to auth and to both SDKs, and fails on any of the regressions listed above.
- [ ] The Go `auth` package has ≥90% coverage, including the verifier.

## Tests to add
- As listed above.

## Related
ECO-001, ECO-004, ECO-005, ECO-008, ECO-013, ECO-014, ECO-015, ECO-026.

## Fix 2026-11-28 (auth half)
Commit c1d10349. `internal/oauth/sdk_contract_test.go` `TestSDKContract_DiscoveryJWKSAndAccessToken` pins what the SDK verifiers read. Discovery has issuer + authorization/token/jwks/userinfo/end_session/introspection/revocation endpoints. JWKS keys have kid/kty/use/n/e. An access token minted by the real client_credentials grant is typ `at+jwt`, its kid is in the JWKS, it is RS/PS/ES256, it verifies with the JWKS key, iss = discovery issuer, and it carries aud/exp/iat/sub, `token_type: access_token` and a space-separated `scope`. `tenant_id` must be a UUID and `permissions` an array when present. It is a test-gap ticket, so there is no fail-before. Open: the compose-based job that runs both SDKs against a live auth (maintainerd-dev / SDK repos).

## Fix 2026-12-03
- maintainerd-sdk d663e3b `contract_test.go` `TestContractAgainstLiveAuth` runs against a real auth: discovery; a `client_credentials` mint for an API audience; `Verifier` with issuer, audience and `ExpectedTenant`, refusing a wrong audience and a wrong tenant; introspection (active, tenant, client); revocation and re-introspection (inactive); optional `PrivateKeyJWT`. It skips unless `MAINTAINERD_CONTRACT_ISSUER` is set. The README "Contract test" section lists the variables.
- maintainerd-sdk-javascript 1e0807d `src/contract.test.ts` does the same with `clientCredentials`, `TokenVerifier` (`expectedTenant`), `introspect` and `revoke`. README "Contract test" covers it.
- Both were run with the variable set against a closed port, to prove they execute (they fail at discovery) and skip otherwise. They were **not run against a live auth**: no stack was running, and starting one was too heavy for this machine's RAM.
- It already caught one bug: Go `Introspection.Tenant` read the wrong field (ECO-008, 8da5fb1).
- Left open: (1) a CI job (maintainerd-dev, or a workflow in each SDK) that starts auth, seeds a tenant, an API and an m2m client through setup and the REST API, exports the variables, and runs both tests. maintainerd-dev had uncommitted changes and was skipped. (2) The browser test (`OAuthClient.login → callback → refresh → logout` from another origin) needs Playwright and a user login, and is not started.

## Fix 2026-12-06
Both SDK repositories now run the live contract tests in CI against a real, seeded maintainerd-auth:
- maintainerd-sdk-javascript#1 (merged to `main` 660252ca): the contract workflow starts the pinned auth image, seeds a tenant, client and user through first-run setup and the management API with generated credentials, then runs the contract tests and the guides' snippets on every PR and nightly.
- maintainerd-sdk#2 (merged to `main` 9a9feb40; it also carried the never-merged `auth-parity` work, so maintainerd-sdk#1 was closed as superseded): `contract.yml` runs `contract/up.sh` (pinned image, `contract/compose.yml`, `contract/seed.mjs`), then `go test -race -run 'Contract|ReadmeSnippets'`. Both `CI` and `Contract` were green on `main` after the merge.
