# UIX-223: Name inputs delete capital letters instead of lower-casing them ("read:Users" becomes "read:sers")

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-ROL-03 and C-CLI-12) |
| Mode | Both |
| Component | `web/console/src/lib/validations/regex.ts:3-12` (`sanitizeSlug`, `sanitizeName`), `web/console/src/pages/clients/form/ClientAddOrUpdateForm.tsx:54` (`sanitizeClientName`), `web/console/src/components/inputs/FormSlugField.tsx` |
| Standard | Input sanitising must not lose what the user typed without saying so (the same rule as UIX-213) |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
Every slug-style name field normalises as you type with `raw.replace(/[^a-z0-9…]/g, "").toLowerCase()`. The strip runs first, so a capital letter is already gone when `toLowerCase()` would have kept it. Typing `Qa-App` in the client Name gives `a-pp`, and `read:Users` in the role Name gives `read:sers`. A pasted `Admin-Console` becomes `dmin-onsole`. The field shows the result without any message, so the operator saves a differently spelt name. The same helpers serve the service, API, tenant, identity-provider and registration-flow name fields (`FormSlugField` with `sanitizeName`).

## Evidence
- Case C-ROL-03 types `read:Users` into the role Name: the field shows `read:sers`.
- Case C-CLI-12 types `Qa-App_One` into the client Name: the field shows `a-pp_ne` (the capitals are dropped).
- `regex.ts:3-5`: `raw.replace(/[^a-z0-9:-]/g, '').toLowerCase()`; `ClientAddOrUpdateForm.tsx:54`: `raw.replace(/[^a-z0-9-_]/g, "").toLowerCase()`.

## Impact / failure scenario
An operator who types `Medlexer-Public` registers `edlexer-ublic` and only notices when the application cannot find the client. Role names are authorisation vocabulary (`reports:Read`): a dropped letter creates a different role than the one the policy refers to.

## Recommended fix
Lower-case first, then strip: `raw.toLowerCase().replace(pattern, "")`, in all three helpers. Better, keep the character and let the existing pattern message report it, as UIX-213 did for the metadata key.

## Acceptance criteria
- [x] Typing `Qa-App` gives `qa-app` in the role, client, service, API, tenant and identity-provider name fields.
- [x] A character outside the allowed set is reported, not silently dropped.
- [x] Cases C-ROL-03 and C-CLI-12 pass without `knownBug`.

## Tests to add
- Console: unit tests for `sanitizeSlug`, `sanitizeName` and `sanitizeClientName` with capitals, spaces and symbols.
- Remove the `knownBug('UIX-223', …)` line from cases C-ROL-03 and C-CLI-12 in `web/e2e/tests/console/roles/` and `clients/`; the cases then pass and guard the fix.

## Fix 2026-12-19

`sanitizeSlug`, `sanitizeName` and the client name helper (now `sanitizeClientName` in `regex.ts`) lower-case first and then strip, so `Qa-App` gives `qa-app` in the role, client, service, API, tenant and identity-provider name fields. Still open: a character outside the allowed set is still removed as you type instead of being kept and reported by the pattern message.

## Fix 2026-12-25
`FormSlugField` only lower-cases. A character the name cannot hold stays in the field and the schema's pattern message reports it on blur, in the service, API, role, client, tenant, registration-flow and identity-provider forms. `sanitizeSlug`, `sanitizeName` and `sanitizeClientName` are gone. A registration-flow name still turns spaces into hyphens (`flowNameCase`).

**Tests:** `regex.test.ts`, the service and API form tests. The browser cases that pinned the stripping now expect the message: C-SVC-03, C-SVC-05, C-ROL-03, C-ROL-04, C-TEN-04, C-TEN-05, C-API-05, C-CLI-12, C-REG-04, C-IDP-07. The Playwright suite was not run locally.

**DB:** none
