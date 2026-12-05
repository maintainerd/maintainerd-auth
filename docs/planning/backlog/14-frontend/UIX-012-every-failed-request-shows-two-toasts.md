# UIX-012: Every failed save shows two error toasts (global mutation handler plus the call site)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · UX |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Console |
| Component | `web/console/src/lib/queryClient.ts`, `hooks/useToast.ts`, call sites in `pages/**` |
| Standard | One owner per user-facing error |
| Found | Frontend audit 2026-12-03 |

## Summary
`queryClient` toasts every failed query **and mutation** globally (deduped by message). Almost every call site also wraps `mutateAsync` in `try { … } catch (error) { showError(error) }`, and `useToast().showError` calls `toast.error` without a `toastId` and often with a different text (it appends `details`). So a failed save shows two toasts with slightly different wording; a cancelled step-up shows two "Step-up authentication required" toasts.

## Evidence
- Global: `lib/queryClient.ts:26-29,40-45` (`QueryCache.onError` and `MutationCache.onError` → `toast.error(message, { toastId: message })`).
- Call site examples: `pages/tenants/components/TenantActions.tsx:99-104`, `pages/settings/components/MembersSettings.tsx:100-106`, `pages/tenants/form/TenantAddOrUpdateForm.tsx:155-175`; hooks too, e.g. `hooks/useEmailTemplates.ts:91`.
- `hooks/useToast.ts` `showError` → `toast.error(errorMessage)` with no id.

## Impact
Noise on the most common failure path; users learn to ignore toasts. Tests that assert "one toast" cannot pass reliably.

## Recommended fix
Pick one owner and write it down:
- Queries: global toast stays (background failures have no call site), except where the page renders its own error state (`meta: { silent: true }`).
- Mutations: **no** global toast. The call site (or the mutation hook's `onError`) shows one message through the error model of UIX-004, so field errors go to fields and only the rest to a toast.
- `StepUpCancelledError` shows nothing (UIX-002).
Then remove the duplicate `showError` calls where a hook already reports.

Preserves: dedupe by message, react-toastify, friendly copy. Styling and theme of toasts are UIX-209.

## Acceptance criteria
- [ ] A failed save shows exactly one toast, or only inline field errors.
- [ ] A failed background query still shows one toast unless the page renders an error state.

## Tests to add
- `queryClient.test.ts`: mutation errors do not toast globally; query errors do unless `meta.silent`.
- One page test asserting a single toast on a failed save.

## Related
UIX-004, UIX-002, UIX-209 (toast theme), UIX-111 (identity toasts).
