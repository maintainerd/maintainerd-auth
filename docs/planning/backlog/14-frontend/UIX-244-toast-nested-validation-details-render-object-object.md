# UIX-244: A nested server validation error is toasted as "Validation failed: Document [object Object]"

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-POL-11 and C-POL-12) |
| Mode | Both |
| Component | `web/console/src/hooks/useToast.ts:20-23` (`describeFieldErrors`: `Object.values(message).join(', ')` on a nested object) |
| Standard | An error shown to the user states the reason (docs/qa/README.md case G) |
| Found | QA run 2026-12-19, console Services/APIs/Permissions/Policies lane |

## Summary
The policy API reports document problems as nested details (`details.document.statement.0.action.0 = "Statement action must be a non-empty name without spaces"`). `describeFieldErrors` flattens only one level, so the toast reads `Validation failed: Document [object Object]` and the form puts nothing on any field. The real reason never reaches the user.

## Evidence
- Case C-POL-11: an action `user read` → POST 400, toast `Validation failed: Document [object Object]`.
- Case C-POL-12: resource `mrn:storage:acme` → the same toast instead of "is not a valid MRN pattern".
- Any form whose backend validates a nested struct can hit this (document, metadata).

## Impact / failure scenario
An author of a policy cannot learn what is wrong with a statement the client cannot check (spaces in an action, malformed MRNs, unknown keys).

## Recommended fix
Flatten nested details recursively (path → message, e.g. `Statement 1 › Action 1: …`) in `describeFieldErrors`, and show the first leaf on the form.

## Acceptance criteria
- [ ] A 400 with nested `details` shows the leaf messages in the toast.
- [ ] Cases C-POL-11 and C-POL-12 pass without `knownBug`.

## Tests to add
- Console: `useToast.test.tsx` with a nested `details` object. Remove the `knownBug('UIX-244', …)` lines from C-POL-11 and C-POL-12 in `web/e2e/tests/console/policies/create.spec.ts`.

## Fix 2026-12-19

`describeFieldErrors` flattens nested `details` recursively (`Document › Statement 2 › Action: …`), and the policy form puts a nested statement-entry error on the entry it names.
