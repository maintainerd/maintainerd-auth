# IDP-043: A display name made only of blanks passes the form and the server and is stored

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-IDP-26) |
| Mode | Both |
| Component | `web/console/src/lib/validations/identityProviderSchema.ts:66-71` (`min(2)` counts blanks), `internal/idp/validation_provider.go:18` (`Required` + `Length(2,100)` on the untrimmed value) |
| Standard | Whitespace-only is treated as empty (docs/qa/README.md, case D) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
A display name of five spaces satisfies `min(2)` on the form and `Required`/`Length(2,100)` on the server, so a provider with an invisible label is created.

## Evidence
- C-IDP-26: Display Name `     ` → no field error, one POST; a crafted request with the same value answers 201.

## Impact / failure scenario
A row and a login button with no visible name.

## Recommended fix
Trim before validating on both sides (yup `.trim()`; `validation.Required` on the trimmed string).

## Acceptance criteria
- [x] A blank display name is refused by the form and the server.
- [x] Case C-IDP-26 passes without `knownBug`.

## Tests to add
- Console and Go validation tests. Remove the `knownBug('IDP-043', …)` line.

## Fix 2026-12-24
- Server: `validDisplayName` validates the trimmed value (`Required` + `Length(2,100)`) for create and update, and the handler stores the trimmed label. Console: `identityProviderSchema.displayName` is `.trim()`med before `required`/`min`.
- Tests: `TestIdentityProviderDisplayName_Trimmed` (Go), a blanks case in `identityProviderSchema.test.ts`. C-IDP-26 no longer carries `knownBug`.
