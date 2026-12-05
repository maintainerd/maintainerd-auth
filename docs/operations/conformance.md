# OpenID conformance

maintainerd-auth is tested with the [OpenID Foundation conformance suite](https://gitlab.com/openid/conformance-suite), the tool the Foundation uses for OpenID Provider certification. The suite runs every night in the **OpenID conformance** job of `.github/workflows/nightly.yml`; its JUnit report and the suite's HTML export of each plan are uploaded as the `conformance-results` artifact. Release preflight item J6 reads that job.

## What runs

| Plan | Variant | Config |
|---|---|---|
| `oidcc-config-certification-test-plan` | discovery and JWKS | `plans/oidcc-config.json` |
| `oidcc-basic-certification-test-plan` | `server_metadata=discovery`, `client_registration=static_client`; the plan itself runs `client_secret_basic`, plus `oidcc-server-client-secret-post` | `plans/oidcc-secret.json` |
| `oidcc-rp-initiated-logout-certification-test-plan` | static client, `response_type=code` | `plans/oidcc-secret.json` |
| `oidcc-test-plan` (`oidcc-server`, `oidcc-refresh-token`, `oidcc-codereuse`) | `client_auth_type=client_secret_post` | `plans/oidcc-secret.json` |
| `oidcc-test-plan` (same modules) | `client_auth_type=private_key_jwt` | `plans/oidcc-private-key-jwt.json` |

Not run, and why:

- **Dynamic registration** (`oidcc-dynamic-certification-test-plan`): discovery does not advertise `registration_endpoint`. DCR is mounted on the control plane only.
- **Implicit, hybrid, `form_post`**: discovery advertises `response_types_supported=["code"]` and `response_modes_supported=["query"]` only (`tests/e2e/discovery_test.go` asserts it).
- **Back-channel logout** (`oidcc-backchannel-rp-initiated-logout`): `NewBackchannelLogoutNotifier` has no production caller, so the OP sends no logout tokens yet (TST-016 case 6).
- **FAPI 2.0**: later (TST-016 case 8).

## How it works

Everything is in `tests/conformance/`:

- `docker-compose.yml`: Postgres 17 (TLS), Redis, the release image built from the repo `Dockerfile` (backend plus the hosted login app), the suite server (`registry.gitlab.com/openid/conformance-suite`, pinned) with MongoDB, an nginx TLS edge, and the runner.
- `gen-secrets.sh`: a job CA valid for two days, one leaf for `op.conformance.test` (issuer), `login.conformance.test` (hosted login: `authorization_endpoint`, `end_session_endpoint`) and `suite.conformance.test`, plus the auth server's keys and `SETUP_BOOTSTRAP_TOKEN`. Nothing is committed.
- The auth container runs with `APP_ENV=production`. The suite's JVM imports the job CA into its trust store before it starts.
- `conformance.py` (the runner, standard library plus Playwright) does the following:
  1. Seeds the OP through its real API: first-run setup with `X-Setup-Token`, the admin's TOTP enrolment and step-up (management writes need `acr=2`), the end user (permanent password, verified email, a profile), and four confidential clients (two `client_secret_basic`, two `private_key_jwt` with an RSA key it generates).
  2. Creates each plan through the suite's REST API and runs its modules one at a time.
  3. Acts as the end user in a real Chromium. The suite's own scripted browser (HtmlUnit) cannot run the hosted login, which is a Vite build loaded as `<script type="module">`. So no `browser` automation is configured: the runner visits every URL the suite publishes for the user, signs in, approves consent, confirms sign-out, and hands control back to the suite. Chromium trusts exactly the job leaf (`--ignore-certificate-errors-spki-list`).
  4. Uploads a screenshot when a module asks for one: the error page the OP kept the browser on, else the sign-in page it showed (`prompt=login`, `max_age=1`). After a logout request it never signs in again: the sign-in page the OP rests on is the result. Such modules end as `REVIEW`: a human must confirm the screenshot, as in certification.
  5. Writes `results/junit.xml`, `results/summary.json` and one HTML export per plan, and exits 1 on a `FAILED`, `INTERRUPTED` or timed-out module, or on a `WARNING` that `warnings-allowlist.json` does not justify.

### Settings the run relaxes

The OIDC certification profiles send no PKCE. The tenant policy `token.require_pkce` and each client's `require_pkce` default to on (RFC 9700), so the seeder turns both off for this tenant's confidential clients, as an operator can. Public clients stay forced. `oidcc-ensure-request-with-valid-pkce-succeeds` still runs.

## Results

The nightly `conformance-results` artifact holds the latest run. The first full run (2026-12-05, suite release v5.3.5) had 53 modules: 28 `PASSED`, 13 `REVIEW`, 1 `SKIPPED` (`oidcc-unsigned-request-object-…`: request objects are refused with `request_not_supported`, as the module allows), 11 `WARNING` (all allow-listed) and no `FAILED`. The `REVIEW` modules and what their screenshot shows:

| Module | Screenshot |
|---|---|
| `oidcc-response-type-missing`, `oidcc-ensure-registered-redirect-uri`, `oidcc-ensure-request-object-with-redirect-uri` | the OP's error page; no redirect to the client |
| `oidcc-prompt-login`, `oidcc-max-age-1` | the sign-in form shown again over a live session |
| `oidcc-rp-initiated-logout-bad-id-token-hint`, `-modified-id-token-hint` | "Sign-out could not be completed"; the session is kept |
| the other six `oidcc-rp-initiated-logout-*` | signed out, resting on the sign-in page; no redirect to an unregistered or missing `post_logout_redirect_uri` |

That run found and fixed five OP bugs: UserInfo rejected POST (415); the authorization endpoint rejected POST; `prompt=none` without a session showed a sign-in form instead of returning `login_required`; a `request` object got an OP error page instead of `request_not_supported` at the client; and a tampered `id_token_hint` signed the browser out without asking.

## Running it locally

```bash
make conformance                                  # everything, then tear down
CONFORMANCE_PLANS="oidcc-basic" make conformance  # one plan (labels from plans.json)
CONFORMANCE_KEEP=1 make conformance               # leave the stack up for debugging
```

Docker with Compose v2 is required. The first run pulls the suite image from `registry.gitlab.com` and builds the auth image, which takes a few minutes. While the stack is up, the suite UI is reachable from the runner's network only. Results are in `tests/conformance/results/`, with `stack.log` holding the auth and suite logs.

## Warnings

`tests/conformance/warnings-allowlist.json` lists every accepted `WARNING` as `module` (or `*`), `condition` (the suite condition class) and a `justification`. An entry without a justification fails the run. The runner prints entries no longer matched by any warning; delete them. Never allow-list a `FAILURE`: fix the OP.

## When a module fails

1. Open the module's log: its URL is in the JUnit `system-out`. Or open `results/<plan>.zip`.
2. Reproduce with `CONFORMANCE_KEEP=1 CONFORMANCE_PLANS=<label> make conformance`.
3. If the OP is wrong, fix it in Go with a regression test that names the module.
4. If the harness is wrong (for example, the login page changed and the runner's selectors in `visit()` no longer match), fix the runner.
