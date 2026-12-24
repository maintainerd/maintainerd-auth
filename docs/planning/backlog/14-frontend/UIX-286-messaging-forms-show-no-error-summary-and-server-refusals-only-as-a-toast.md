# UIX-286: The messaging configure forms have no error summary, no field errors from the server and no client maximum on text fields

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-MSG-05, C-MSG-11, C-MSG-15, C-MSG-36, C-MSG-43) |
| Mode | Both |
| Component | `web/console/src/pages/messaging/email/EmailConfigPage.tsx` and `…/sms/SMSConfigPage.tsx` (no `FormErrorSummary`; `onSubmit` catches with `showError(e)` only and never calls `applyServerErrors`; the yup schemas have no `.max()` on host, username, from name or reply-to) |
| Standard | docs/qa/README.md cases B, D and G; every other console form has the summary and maps server errors |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
Every other configure and edit form of the console shows a "N fields need attention" summary and puts a server validation error on the field it names. The two messaging forms do neither, and let a text longer than the server accepts (255) go to the server.

## Evidence
- C-MSG-05: an empty From Address shows its inline message, but no summary counts it.
- C-MSG-36: two invalid SMS fields (Account SID 256 characters, Daily Send Limit -1) show no "2 fields need attention".
- C-MSG-11 / C-MSG-15: a 256-character host or username is sent; the server answers 400 ("Host must not exceed 255 characters"), which appears only as a toast, and the field is not marked.
- C-MSG-43: the server's "Provider must be one of …" is a toast; nothing on the provider field.

## Impact / failure scenario
A person fixing a long form has no count of what is left, and a server refusal gives no field to correct (the toast closes in seconds).

## Recommended fix
Add `FormErrorSummary` to both pages, add `.max(255)` (SID/host/username/from name/reply-to) and `.max(50)` (sender id, from number) to the schemas, and route the 400 `details` through `applyServerErrors` with a field map (`host`, `port`, `username`, `from_address`, `from_name`, `reply_to`, `provider`, `account_sid`, `from_number`, `sender_id`, `daily_send_limit`).

## Acceptance criteria
- [ ] Both forms show the summary and count their invalid fields.
- [ ] A 256-character host, user name or sender name is refused on the field before any request.
- [ ] A server 400 marks the field it names.
- [ ] Cases C-MSG-05, C-MSG-11, C-MSG-15, C-MSG-36 and C-MSG-43 pass without `knownBug`.

## Tests to add
- Console: component tests for both pages (summary count, max lengths, server error mapping).
- Remove the `knownBug('UIX-285', …)` lines from `web/e2e/tests/console/messaging/`.
