# UIX-004: The console branches on one backend error code; 403, 5xx and the new codes all read as "not found" or a generic toast

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Consistency |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Console |
| Component | `web/console/src/services/api/client.ts`, `components/details/DetailLayout.tsx`, `hooks/useToast.ts`, `lib/queryClient.ts` |
| Standard | RFC 9110 status semantics, RFC 6749 §5.2, the backend envelope `{success, error, code, details}` (`internal/platform/response/response.go:116-140`) |
| Found | Frontend audit 2026-12-03 |

## Summary
The backend now speaks a richer error contract: 404 for missing **and** cross-tenant records (MTN-020), machine codes `step_up_required`, `reauthentication_required`, `tenant_unavailable`, `maintenance_mode`, `tenant_managed_by_controller`, `insufficient_scope`, `invalid_token`, RFC 6749 bodies on protocol endpoints, a 1 MiB body cap (413) and a per-tenant management ceiling (429 + `Retry-After`). The console handles 429 well and `step_up_required`; everything else is either the backend sentence in a toast or a fixed per-status sentence. Every detail page shows "X not found" for any failure.

## Evidence
- Only one code is branched on: `services/api/client.ts:225-226`.
- `ApiError` keeps `code` (`:261-266`) but no consumer reads it (`grep "\.code ===" src` → only that line).
- Fixed messages per status, 413 falls to the default (`:38-57`).
- `components/details/DetailLayout.tsx:47-55`: `isError` → "not found" card, whatever the status (e.g. `pages/clients/details/ClientDetailsPage.tsx:45`).
- `useToast().showError` concatenates `details` keys into user text (`hooks/useToast.ts:40-50`, "field: message").
- Codes emitted by the backend: `grep ErrorWithCode internal` → `step_up_required` ×5, `tenant_unavailable` ×4, `maintenance_mode` ×2, `reauthentication_required`, `tenant_managed_by_controller`, `insufficient_scope`, `invalid_token`.

## Impact
An admin without a permission sees "Client not found" and assumes data loss. A 500 looks like a deleted record. A tenant put into maintenance mid-session shows random toasts instead of one banner. Support cannot tell these apart from screenshots.

## Recommended fix
1. `shared/api/errors.ts`: one table `code → { kind, title, action }` with kinds `forbidden | not-found | conflict | validation | rate-limited | unavailable | tenant-unavailable | maintenance | session | step-up | unknown`, plus a status fallback (401 session, 403 forbidden, 404 not-found, 409 conflict, 413 "too large (limit 1 MiB)", 429 rate-limited, 5xx unavailable). Read RFC 6749 bodies (`error_description`) when `success` is absent.
2. `DetailLayout` takes the error and renders the kind: not-found keeps today's copy; forbidden says "You don't have access to this X"; unavailable offers Retry.
3. App-level kinds (`tenant-unavailable`, `maintenance`, `session`) go to the boot layer (UIX-005, UIX-011), not to toasts.
4. Validation `details` map to fields (one helper, UIX-016) and are not concatenated into toasts.
5. Share the table with identity (UIX-104) once the shared runtime package exists.

Preserves: `ApiError`, the 429 `Retry-After` handling, no retries on 4xx, friendly default copy.

## Acceptance criteria
- [ ] A 403 on a detail page shows the forbidden state, a 404 the not-found state, a 5xx the retry state.
- [ ] `maintenance_mode` and `tenant_unavailable` during a session show one banner or screen, not toasts.
- [ ] 413 names the limit.
- [ ] No toast shows raw field keys.

## Tests to add
- `shared/api/errors.test.ts`: every backend code and status maps to a kind.
- `DetailLayout.test.tsx`: three error kinds render three states.

## Related
MTN-020, ARC-007, OAU-015, PLT-022, MTN-019, UIX-005, UIX-012, UIX-104 (identity), UIX-016.

## Fix 2026-12-03
- `services/api/errors.ts`: `errorKind()` maps every backend code and status to one kind (`not-found | forbidden | conflict | validation | too-large | rate-limited | unavailable | tenant-unavailable | session | step-up | unknown`).
- API client: RFC 6749 bodies read (`error` → code, `error_description` → message); 413 says "The limit is 1 MiB"; 429 handling unchanged.
- `DetailLayout` takes the query `error`: 404 → not-found copy, 403 → "You don't have access", 5xx/network → "Couldn't load this page" with Try again. All 17 detail pages pass `error`.
- `tenant_unavailable`/`maintenance_mode` → one screen, no toasts (UIX-005).
- Left open: item 4 (validation `details` mapped to fields instead of being concatenated into toasts) belongs with UIX-016's shared server-field-error helper; sharing the table with identity waits for the shared runtime package (UIX-210/UIX-104).
- Tests: `services/api/errors.test.ts` (every code and status, 413 copy, RFC 6749 body), `components/details/DetailLayout.test.tsx` (404/403/503 states).
