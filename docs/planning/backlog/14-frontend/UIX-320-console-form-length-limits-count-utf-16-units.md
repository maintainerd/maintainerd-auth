# UIX-320: The console forms count length limits in UTF-16 units, so an emoji counts twice and a limit the server allows is refused

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-WHK-12) |
| Mode | Both |
| Component | `web/console/src/lib/validations/*.ts` (yup `.max()` / `.min()` on strings, 24 schema files), first seen in `webhookSchema.ts:17` |
| Standard | The form and the server agree on every limit; a limit stated in characters counts characters (Unicode code points) |
| Found | QA run 2026-12-23 (console Webhooks, case C-WHK-12); split from IAM-040 when the server side was fixed (PR #163) |

## Summary
yup's string `.max(n)` and `.min(n)` compare `value.length`, which counts UTF-16 code units. A character outside the Basic Multilingual Plane (an emoji, many CJK extension characters) is two units. The server now counts characters (`validation.RuneLength`, IAM-040), so the console refuses values the server accepts: a webhook description of 400 emoji is 400 characters (limit 500) but 800 units, and the form refuses it past 250.

## Evidence
- Case C-WHK-12: `'😀'.repeat(400)` in the webhook description shows a field error; the server accepts the same value.

## Impact / failure scenario
An admin typing emoji or rare scripts hits a limit at half the stated length, on every console form with a length rule.

## Recommended fix
One shared yup helper that counts code points (`[...value].length`), used for every string length rule in `web/console/src/lib/validations`, with the same messages. Do it once in the shared validation layer, not per form.

## Acceptance criteria
- [ ] Every console string length rule counts code points.
- [ ] Case C-WHK-12 passes without `knownBug`.

## Tests to add
- Vitest: the helper at the limit with ASCII, accented letters and emoji (n, n+1). Remove the `knownBug('UIX-320', …)` line from C-WHK-12 in `web/e2e/tests/console/webhooks/form.spec.ts`.

## Fix
One shared helper, `lib/validations/stringLength.ts` (`minChars`, `maxChars`, `charCount`), counts code points; every string length rule in the validation schemas uses it with the same messages. Vitest: `stringLength.test.ts` (ASCII, accented letters, emoji and CJK at n and n+1). The marker is removed from C-WHK-12.
