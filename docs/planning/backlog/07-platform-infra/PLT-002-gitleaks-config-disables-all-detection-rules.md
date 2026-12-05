# PLT-002: Repository `.gitleaks.toml` replaces the default ruleset with zero rules, so the CI and pre-commit leak scans can never fail

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code + reproduced locally with gitleaks v8.30.1) |
| Mode | Both |
| Component | `.gitleaks.toml`, `.github/workflows/security.yml`, `.githooks/pre-commit` |
| Standard | OpenSSF Baseline OSPS-BR-07 (secret scanning); OWASP ASVS V14.2 (build pipeline); CWE-798 |

## Summary
The repo-level `.gitleaks.toml` contains only a `title` and a path allowlist. It has no `[[rules]]` and no `[extend] useDefault = true`. Passed via `--config`, it **replaces** gitleaks' built-in detectors with an empty set, so every scan reports "no leaks found". Both the CI job and the pre-commit hook pass this file explicitly, so the advertised credential-scanning gate has been inert since it was introduced (2026-04-06).

## Evidence
`.gitleaks.toml` (entire effective content):
```toml
title = "maintainerd/auth gitleaks config"

[allowlist]
description = "Sample/example files — placeholder values only, no real secrets."
paths = [
  '''examples/quickstart/''',
]
```
`.github/workflows/security.yml:131-140`:
```yaml
gitleaks detect \
  --source . \
  --redact \
  --no-banner \
  --config .gitleaks.toml \
  --exit-code 1 \
```
`.githooks/pre-commit:17-18`: `gitleaks protect --config .gitleaks.toml ...`

Local reproduction: a temporary dir in `/tmp` holding a synthetic GitHub PAT (`ghp_` + 36 random chars) and a synthetic AWS key. No repo files were scanned.
- `gitleaks detect --no-git --source $T` (default rules): exit code 7 (leaks found).
- `gitleaks detect --no-git --source $T --config .../maintainerd-auth/.gitleaks.toml`: `no leaks found`, exit 0.

History: `git log --follow -- .gitleaks.toml` shows the file was created in `84633ed4` (2026-04-06), when the scan was split into its own workflow, and has never contained rules or `[extend]`. The fingerprints in `.gitleaksignore` show that an earlier run with default rules did produce findings.

## Impact / failure scenario
A developer commits a real credential (DB password, JWT private key, SMTP password, cloud key). The pre-commit hook and the CI "Gitleaks (full history)" job both pass. The release preflight (`docs/operations/release-preflight.md` K6/K7) and the OpenSSF Baseline claim in the README rest on a control that cannot fire. For an IdP this is the main guard against shipping signing or encryption keys in source.

## Root cause
In gitleaks v8, a config file only inherits the default rules when it sets `[extend] useDefault = true`. The file was written as an allowlist overlay without that stanza.

## Recommended fix
Add the extend stanza and keep the allowlist:
```toml
[extend]
useDefault = true
```
Then run `gitleaks detect --config .gitleaks.toml` over full history once, triage the findings, and refresh `.gitleaksignore`. Add a CI self-test so the gate cannot silently go vacuous again.

## Acceptance criteria
- [ ] `gitleaks detect --config .gitleaks.toml` flags a synthetic `ghp_…` token placed outside `examples/quickstart/`.
- [ ] The CI Gitleaks job fails on a seeded canary in a throwaway branch.
- [ ] The pre-commit hook blocks a staged synthetic credential.
- [ ] A full-history re-scan has been triaged and the results recorded.

## Tests to add
- CI step (or a `make leaks-selftest` target) that writes a canary to a temp dir and asserts `gitleaks detect --no-git --config .gitleaks.toml` exits non-zero.

## Related
- PLT-026 (workspace credential-file hygiene). The same blind spot applies to any sibling repo that copied this config.

## Fix 2026-11-28
- `.gitleaks.toml`: added `[extend] useDefault = true`, so the built-in rules apply again; the path allowlist is kept.
- Full-history scan with the fixed config: 158 hits, all triaged as false positives (example tokens and curl auth in `docs/`, placeholder `...` PEM blocks in the old `doc/`, synthetic JWT and key fixtures in `*_test.go`). Their fingerprints were added to `.gitleaksignore`; a rescan now exits 0.
- CI (`security.yml`) gained a self-test step that plants a synthetic `ghp_` token and fails the job if the config does not flag it.
- Verified locally: the canary is flagged (exit 1), and history is clean after triage (exit 0).
