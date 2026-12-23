# IAM-040: Request length limits count bytes, so a description under the limit in characters is refused

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-PRM-08) |
| Mode | Both |
| Component | `internal/iam/validation_permission.go` and every other `validation.Length(min, max)` in `internal/*/validation_*.go` (ozzo-validation's `Length` counts bytes; `RuneLength` counts characters) |
| Standard | A limit shown to the user is in characters |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
The console and the API docs state limits in characters (a description of at most 200). The server uses ozzo `validation.Length`, which counts bytes. A description of 200 `é` is 400 bytes and is answered `Validation failed: Description Description must be at most 200 characters`, though the form accepted it and the text is within the limit.

## Evidence
- Case C-PRM-08: create a permission with a 200-character description made of `é`. The form passes it, `POST /api/v1/permissions` answers 400 with the message above, and the toast shows it.
- Case C-TEN-19 (QA run 2026-12-23, console Tenants): a tenant description of 200 `ü` is refused by `POST /tenants` (`Length(8, 200)` counts 400 bytes) although the form accepts it.
- The same rule is used for descriptions and display names in permissions, APIs, services, policies, roles and others (`validation.Length(` in `internal/*/validation_*.go`).
- The console schemas (yup `.max(n)`) count UTF-16 code units, i.e. close to characters, so the two sides disagree for any non-ASCII text.

- Also seen in C-WLI-19 (workload identity): a federation name of 100 characters is refused when it is made of accented letters or emoji (`é` ×51 or `🔐` ×50 answer `name must be between 1 and 100 characters`), while the form counts characters. Names of 50 `é` (100 bytes) are accepted.

## Impact / failure scenario
An admin writing a 150-character description in Japanese, Greek or with accents gets a refusal for a text that is under the stated limit, with a message that contradicts what they typed.

## Recommended fix
Use `validation.RuneLength` for user-facing text fields (and keep `Length` only where a byte cap is the intent, e.g. a column width), then add one case per area with multi-byte text at the limit.

## Acceptance criteria
- [ ] A description of exactly the documented number of multi-byte characters is accepted; one more is refused with the same message.
- [ ] Client and server agree on the limit for non-ASCII input.

## Tests to add
- Go: table tests per DTO `Validate()` with `é` repeated at the limit and limit+1.
- Remove the `knownBug('IAM-040', …)` line from C-PRM-08 in `web/e2e/tests/console/permissions/create.spec.ts` (and any other case that carries it, e.g. C-TEN-19 in `web/e2e/tests/console/tenants/create.spec.ts`).
