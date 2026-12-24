# UIX-294: A cleared number field on the security forms is turned into a number and saved

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-SEC-22, C-SEC-32, C-SEC-42, C-SEC-52, C-SEC-62, C-SEC-72 and C-SEC-82 for a cleared field; C-SEC-23, C-SEC-33, C-SEC-43, C-SEC-53, C-SEC-73 and C-SEC-83 for a value below the minimum) |
| Mode | Both |
| Component | `web/console/src/pages/security/*/…ConfigPage.tsx` (`parseInt(e.target.value) || 0`, `Number(value) || 1`) and the matching `lib/validations/*Schema.ts` |
| Standard | A required field left empty is refused with its own message (docs/qa/README.md case B) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
Clearing a number box and pressing Save Changes does not show "required": the box is coerced to 0 or 1 on change, and the form saves that number. The person's Progression Reset, Distinct Accounts Limit and the like change to 1 without a word.

## Evidence
- C-SEC-42: clear Progression Reset (hours), Save Changes → "Lockout configuration saved successfully"; the view tab now reads "Progression reset 1 hour".
- The same on every configure page that has a number field (MFA keeps `mode: onSubmit` and coerces too).
- A value below the minimum behaves the same: 0 in Temporary Password Validity or Access Token TTL is saved as 1 (the view tab then reads "1 hour", "1 minute"), and an error that was shown does not clear when the value is corrected (the forms validate on submit only). The Tokens page is the exception: its Clock Skew field is refused correctly (C-SEC-63 passes).

## Impact / failure scenario
A slip of the Delete key changes a security policy (a lockout reset window of 1 hour, a velocity limit of 1) and reports success.

## Recommended fix
Keep the typed text in the form state (`valueAsNumber` with `NaN` → `undefined`), mark the field required in the schema and let `FormErrorSummary` count it; do not coerce in `onChange`.

## Acceptance criteria
- [ ] A cleared number field shows its required message, the summary counts it, `aria-invalid` is set, and nothing is sent.
- [ ] The seven B cases of the security pages pass without `knownBug`.

## Tests to add
- Console: per page test (clear, submit → required).
- Remove the `knownBug('UIX-294', …)` line from the B case of `web/e2e/tests/console/security/settings.spec.ts`.
