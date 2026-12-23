# UIX-253: A failed write is sent twice: the console retries every mutation once on a 5xx

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, case C-INV-10) |
| Mode | Both |
| Component | `web/console/src/lib/queryClient.ts:30-33,58-65` (`shouldRetry` is set on `mutations` as well as `queries`) |
| Standard | A non-idempotent write is never replayed without the user asking (docs/qa/README.md, case F) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
The query client gives mutations the same retry policy as queries: any status that is not 400/401/403/404/409/422 is retried once. A POST that the server answered with a 500 is therefore sent a second time, silently, and the user sees one error toast for two requests. For a create that failed after its side effect (a stored row, a sent mail) this doubles the damage.

## Evidence
- Case C-INV-10 stubs `POST /api/v1/invite` with a 500 and clicks Send Invite once: two `POST /api/v1/invite` leave the browser.
- With a real delivery failure (C-INV-09, see IDP-038) the two requests leave two pending invitations behind.
- `queryClient.ts:58-65`: `mutations: { retry: shouldRetry }`.

## Impact / failure scenario
A create or a send that fails with a 5xx after its side effect repeats the side effect: two invitations, two mails, two rows. The user is told about one failure.

## Recommended fix
Set `mutations.retry` to `false` (keep the single retry for queries). Where a mutation is idempotent and a retry is wanted, opt in on that hook.

## Acceptance criteria
- [ ] A write answered with a 5xx is sent once.
- [ ] Case C-INV-10 passes without `knownBug`.

## Tests to add
- Console: `queryClient.test.ts` (a mutation that rejects with a 500 is called once). Remove the `knownBug('UIX-253', …)` line from C-INV-10.
