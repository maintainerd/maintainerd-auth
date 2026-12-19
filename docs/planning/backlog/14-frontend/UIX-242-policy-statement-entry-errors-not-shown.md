# UIX-242: An empty resource or action entry in the policy editor is counted in the error summary but shows no message

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-POL-03) |
| Mode | Both |
| Component | `web/console/src/pages/policies/form/components/StatementField.tsx:163,224` (`statementErrors?.resource` / `?.action`), `web/console/src/lib/validations/policySchema.ts:22-31` (per-entry `required`) |
| Standard | Every invalid field shows its own message and `aria-invalid` (docs/qa/README.md case B) |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
Submitting the create form with the default empty statement shows "3 fields need attention", but only the Policy Name has a message. The empty Resource and Action entries are highlighted nowhere and say nothing, so the user cannot tell which fields the summary means.

## Evidence
- Case C-POL-03: Create Policy with only a name. The summary counts 2 entries; no "Resource cannot be empty" / "Action cannot be empty" text is on the page and neither input is `aria-invalid`.
- Yup reports an array-entry error at `action[0]`, so `errors.document.statement[i].action` is an array of entry errors with no `.message`. `StatementField` reads `statementErrors.action.message`, which is `undefined`, so nothing renders.

## Impact / failure scenario
A person who clears or never fills a resource/action sees a count but no field to fix. Forms that look broken here are abandoned or re-submitted blindly.

## Recommended fix
Render the entry error next to the entry (`statementErrors?.action?.[i]?.message`) and set `aria-invalid` on that input; keep the array-level message (`min`) for the empty list.

## Acceptance criteria
- [ ] An empty resource or action entry shows its message under the list and its input is `aria-invalid`.
- [ ] The summary count matches the messages shown.

## Tests to add
- Console: `StatementField` test with an entry error. Remove the `knownBug('UIX-242', …)` line from case C-POL-03 in `web/e2e/tests/console/policies/create.spec.ts`.

## Fix 2026-12-19

`StatementField` renders each entry error (`statement[i].action[j]`) under its list and marks that input `aria-invalid`; the list-level message is kept.
