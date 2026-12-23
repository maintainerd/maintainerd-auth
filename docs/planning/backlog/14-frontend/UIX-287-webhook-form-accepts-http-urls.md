# UIX-291: The webhook form accepts http:// URLs; only the server refuses them, after the round trip

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-WHK-06) |
| Mode | Both |
| Component | `web/console/src/lib/validations/webhookSchema.ts:12-16` (`yup.string().url()` accepts any scheme) |
| Standard | The form checks what the server will refuse (docs/qa/README.md case C) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The server accepts only https endpoints (`webhook URL must use https`) and refuses internal addresses. The form validates "is a URL", so `http://hooks.example.com/x` passes it and the person is told only by the 400 that follows (case C-WHK-07 shows the server's answer on the field).

## Evidence
- Case C-WHK-06: `http://hooks.qa.example/plain` → Create Webhook sends a POST; the form should refuse it first with a message naming https.

## Impact / failure scenario
A trip to the server, and a toast-sized hint, for a mistake the form can see.

## Recommended fix
Add a `.test("https", …)` to the schema (`value.startsWith("https://")`) with its own message; the private-address rule stays on the server.

## Acceptance criteria
- [ ] `http://…` shows an https message on the URL field and sends nothing.
- [ ] Case C-WHK-06 passes without `knownBug`.

## Tests to add
- Console: `webhookSchema.test.ts` (http refused, https accepted).
- Remove the `knownBug('UIX-286', …)` line from `web/e2e/tests/console/webhooks/form.spec.ts`.
