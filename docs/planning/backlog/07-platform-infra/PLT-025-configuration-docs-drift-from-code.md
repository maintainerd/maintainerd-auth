# PLT-025: Configuration docs drift from the code: invalid `SECRET_PROVIDER` values in the edge guide, a "removed" `ENV` that is still read, and credential env vars that bypass the secret provider

| Field | Value |
|---|---|
| Status | ✅ Done (item 6 stays with PLT-017) |
| Type | Tech debt |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `docs/contributing/environment-variables.md`, `docs/operations/edge-and-security-hardening.md`, `internal/platform/config/*`, `internal/platform/security/captcha.go`, `internal/event/amqp.go` |
| Standard | OWASP ASVS V14.1.x (documented secure configuration) |

## Summary
`environment-variables.md` calls itself the "single source of truth … generated from the actual `config.Init()`", but several entries are wrong in ways that cause failed deployments or weaker security. Some credential-bearing variables are read with `os.Getenv` and never pass through `SECRET_PROVIDER`/`SECRET_STRICT`, despite the config package's stated rule that credentials go through the configured provider.

## Evidence
1. `docs/operations/edge-and-security-hardening.md:114-115` tells operators to "set `SECRET_PROVIDER` to `aws`, `gcp`, `azure`, or `vault`". `internal/platform/config/secret_manager.go:401` only accepts `env, file, aws_secrets, aws_ssm, vault, gcp, azure_kv`, so `aws` and `azure` fail startup with "invalid SECRET_PROVIDER". `environment-variables.md:95` omits `gcp`.
2. `environment-variables.md:150-155` lists `ENV` under "no longer read by the code", but `internal/platform/middleware/security_middleware.go:336` still honours `ENV=production` for HSTS.
3. `environment-variables.md:43-44` documents `TRUST_ALL_PROXIES`/`TRUSTED_PROXY_CIDRS` default as "(unset)". The effective default trusts all RFC1918/ULA ranges (detail in PLT-005).
4. Credentials read directly from the environment, outside the provider abstraction (`config.go:204-209` says credentials follow the provider):
   - `CAPTCHA_SECRET`: `internal/platform/security/captcha.go:52` (`os.Getenv`)
   - `RABBITMQ_URL` (embeds the broker password): `internal/event/amqp.go:45`
   - `VAULT_TOKEN`, `VAULT_SECRET_ID`: `secret_manager.go:155`, `secret_manager_vault.go:100` (bootstrap credentials for the provider itself, which is acceptable, but should be documented as such)
5. `internal/platform/config/config.go:19`: the comment says `AppEnv` "defaults development". It defaults to production (`:151`).
6. JWT rotation variables and procedure are wrong in the runbook (detail in PLT-017).

## Impact / failure scenario
An operator following the hardening guide sets `SECRET_PROVIDER=aws` and the service refuses to start. Teams that adopt Vault/AWS SM with `SECRET_STRICT=true` still have CAPTCHA and RabbitMQ credentials sitting in plain env vars, which defeats the purpose of strict mode. Reviewers relying on the env reference under-estimate proxy trust.

## Root cause
Docs are maintained by hand despite the "generated from code" claim, and secret loading is not centralised for late-added integrations.

## Recommended fix
- Fix the provider names in the edge guide and add `gcp` to the env reference.
- Either stop reading `ENV`, or move it out of the "no longer read" table (preferably remove it with APP_ENV validation, see PLT-012).
- Load `CAPTCHA_SECRET` and `RABBITMQ_URL` via `config.LoadSecretStringOptional` so they follow `SECRET_PROVIDER`/`SECRET_STRICT`.
- Add a test that extracts every `GetEnv*`/`os.Getenv`/`loadSecret*` key from the code and diffs it against the env reference table.

## Acceptance criteria
- [ ] Every `SECRET_PROVIDER` value in any doc is accepted by `ValidateSecretProvider`.
- [ ] A doc-sync test fails when a new env var is read but undocumented, or documented but unread.
- [ ] `CAPTCHA_SECRET` and `RABBITMQ_URL` resolve through the configured provider.

## Tests to add
- `docs_env_sync_test.go` (go/ast scan of `internal/` and `cmd/` vs. parsed markdown table).

## Related
- PLT-005, PLT-012, PLT-017.

## Fix 2026-11-28 (second pass)
Commit `350020b6`.
- Item 1: the edge guide now lists `aws_secrets`, `aws_ssm`, `gcp`, `azure_kv`, `vault` (`aws` and `azure` fail `ValidateSecretProvider`). The env reference lists all seven values including `gcp`, says which credentials load through the provider, and notes that `VAULT_TOKEN`/`VAULT_SECRET_ID` are the provider's own bootstrap credentials.
- Item 2: already resolved before this pass. `isProduction` documents `ENV` as a legacy alias, and the env reference lists it as such in the renamed-variables table.
- Item 3: re-checked. `TRUSTED_PROXY_*` docs are part of PLT-005.
- Item 4: `config.Init` loads `CAPTCHA_SECRET` and `RABBITMQ_URL` with `LoadSecretStringOptional`, so they follow `SECRET_PROVIDER`/`SECRET_STRICT`. `VerifyCaptcha` and `NewAMQPConfigFromEnv` use those values once `config.SecretsLoaded` is set; the environment is read only when `Init` never ran (tests, tools).
- Item 5: already correct (`AppEnv` defaults to production, and the comment says so).
- Test: `TestVerifyCaptcha_UsesProviderLoadedSecret` (after `Init`, an env-only secret is ignored and the provider value is used). It did not build before. The security, config, event, authn and secpolicy packages pass.
Not done: the generated doc-sync test (a go/ast scan of every env read against the reference table) and item 6 (PLT-017 owns the rotation runbook).

## Fix 2026-11-28 (sweep)
Commit `e1991fbc`. The doc-sync test: `TestEnvironmentReferenceCoversCode` (config package) parses every non-test Go file under `internal/` and `cmd/` with `go/ast`, collects the string-literal first argument of `os.Getenv`, `os.LookupEnv`, `GetEnvOrDefault` and the secret loaders (`loadSecret`, `LoadSecret*`, `GetSecret*`), and fails for each name that `docs/contributing/environment-variables.md` does not mention in backticks. It also fails if it finds fewer than 20 reads (a stale reader list). It passes on HEAD; removing the `SHUTDOWN_DELAY_SECONDS` and `TRUSTED_PROXY_HOPS` rows made it fail naming both. Item 6 (rotation runbook) is PLT-017's.
