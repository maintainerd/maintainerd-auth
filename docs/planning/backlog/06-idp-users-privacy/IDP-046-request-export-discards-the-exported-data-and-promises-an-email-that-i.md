# IDP-046: "Request export" discards the exported data and promises an email that is never sent

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-120) |
| Mode | Both |
| Component | `web/identity/src/services/api/account/index.ts:258-262`, `web/identity/src/pages/account/data/AccountDataPage.tsx:14-23,38-47`; `GET /account/export` (`internal/user/handler_account.go` `ExportAccountData`) |
| Standard | GDPR Art. 15 / 20 (access and portability); the page's own copy |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
`GET /account/export` answers 200 with the whole export inline (`data.schema_version`, profile, sessions, identities, auth events …) and no `download_url` or `message`. The page keeps only `download_url` and `message`, finds neither, and shows "Your export is being prepared. You will receive an email when it is ready." The data the server just returned is dropped, and no email exists to follow (the export is synchronous). The person ends with no copy of their data.

## Evidence
- Case I-ACC-120: `GET /account/export` → 200 with the full document; clicking "Request export" shows the "being prepared … email" message and never a "Download your export" link.

## Impact / failure scenario
The self-service data-portability right (Art. 20) cannot be exercised from the UI; the copy tells the person to wait for a message that never arrives.

## Recommended fix
Either make the page offer the response as a file (build a `Blob` from `data` and show "Download your export"), or make the API genuinely asynchronous (queue the export, email a link, return `{message}`); in both cases the copy has to be true.

## Acceptance criteria
- [ ] After "Request export" the person can download a JSON file with their data, or an email with a working link is sent.
- [ ] Case I-ACC-120 passes without `knownBug`.

## Tests to add
- Remove the `knownBug('IDP-046', …)` line in I-ACC-120 (`web/e2e/tests/identity/account/data.spec.ts`); add a download assertion.
