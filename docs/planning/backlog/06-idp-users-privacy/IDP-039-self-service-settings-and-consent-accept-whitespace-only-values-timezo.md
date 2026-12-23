# IDP-039: Self-service settings and consent accept whitespace-only values (timezone, language, locale, policy_version)

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases I-ACC-86 and I-ACC-139) |
| Mode | Both |
| Component | `internal/user/validation_setting.go:9-11` (`NilOrNotEmpty` does not trim), `internal/user/handler_user_consent.go` (`RecordConsentRequestDTO.Validate`) |
| Standard | Server validation matches the client's; same class as TEN-028, IAM-039 and IAM-041 |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
`POST /user-settings {"timezone":"   "}` answers 200 and stores three spaces; `locale` and `preferred_language` behave the same. `POST /account/consent` with `policy_version: "   "` is recorded. The validators check non-empty and length but never trim.

## Evidence
- Case I-ACC-86: whitespace-only timezone → 200, `GET /user-settings` returns the blank timezone.
- Case I-ACC-139: whitespace-only `policy_version` → 200, a ledger row with a blank version.
- The empty string is refused (400 "cannot be blank"), so only the trim is missing.

## Impact / failure scenario
Blank values reach the locale resolver and the consent ledger, where a policy version of spaces can never be matched to a document version.

## Recommended fix
Trim in the DTO `Validate` (or a shared `valid.NotBlank` rule) before the length checks, for the three settings fields and `policy_version`.

## Acceptance criteria
- [ ] A whitespace-only value answers 400 on each field.
- [ ] Cases I-ACC-86 and I-ACC-139 pass without `knownBug`.

## Tests to add
- Go: validation cases for whitespace-only values. Remove both `knownBug('IDP-039', …)` lines in `web/e2e/tests/identity/account/settings.spec.ts` and `data.spec.ts`.
