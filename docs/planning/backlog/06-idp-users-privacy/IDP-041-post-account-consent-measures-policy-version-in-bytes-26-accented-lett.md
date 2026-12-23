# IDP-041: POST /account/consent measures policy_version in bytes: 26 accented letters are refused

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-129) |
| Mode | Both |
| Component | `internal/user/handler_user_consent.go:37-38` (`len(r.PolicyVersion) > 50`) |
| Standard | Limits count characters (docs/qa/README.md case D); the column is VARCHAR(50) |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
`RecordConsentRequestDTO.Validate` uses `len()` (bytes). The column `user_consents.policy_version` is `VARCHAR(50)`, which counts characters, so a 50-character multi-byte version (`é` × 50 = 100 bytes) is refused while it would fit.

## Evidence
- Case I-ACC-129: `policy_version: "é".repeat(50)` → 400 "policy_version must be at most 50 characters"; 50 ASCII characters → 200.

## Impact / failure scenario
Policy versions in non-Latin scripts get half the length that the schema allows. Low: versions are normally short ASCII.

## Recommended fix
`utf8.RuneCountInString` (or ozzo `RuneLength(1, 50)`).

## Acceptance criteria
- [ ] 50 multi-byte characters are saved, 51 refused.
- [ ] Case I-ACC-129 passes without `knownBug`.

## Tests to add
- Go: a multi-byte boundary test. Remove the `knownBug('IDP-041', …)` line in `web/e2e/tests/identity/account/data.spec.ts`.
