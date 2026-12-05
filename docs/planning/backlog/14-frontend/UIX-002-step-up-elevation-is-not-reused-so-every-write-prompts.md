# UIX-002: The elevated step-up credential is used for one request and thrown away, so every management write prompts again

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · UX |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Console |
| Component | `web/console/src/services/api/client.ts`, `services/api/stepUp.ts`, `components/stepup/StepUpProvider.tsx`, `components/stepup/StepUpDialog.tsx`, `services/api/mfa.ts` |
| Standard | NIST SP 800-63B §4.3 reauthentication window; Keycloak/Auth0 step-up (`max_age`, `acr`) reuse within the window |
| Found | Frontend audit 2026-12-03 |

## Summary
`05e6f955` made every management write require step-up (acr=2 and a fresh `auth_time`, default window 300 s, per tenant). The console's interceptor catches 403 `step_up_required`, runs the dialog, retries **that one request** with the elevated Bearer, and forgets it. The session cookie is still acr=1, so the next write 403s and prompts again, even seconds later. An admin editing three things in a row passes three second-factor ceremonies.

Two smaller gaps: an admin with no factor gets a dead end ("Set up MFA first") with no link, and cancelling produces a generic "Step-up authentication required" toast twice (see UIX-012).

## Evidence
`services/api/client.ts:225-236`:
```ts
if (error.response?.status === 403 && stepUpCode === 'step_up_required' && original && !original._stepUpRetry) {
  original._stepUpRetry = true
  try {
    const elevatedToken = await requestStepUp()
    original.headers.Authorization = `Bearer ${elevatedToken}`
    return axiosInstance(original)
```
`expires_in` is returned and never read (`services/api/mfa.ts:80-83`). Backend window: `internal/platform/middleware/jwt_middleware.go:226` (`DefaultStepUpTTLSeconds = 300`), `:259-262` (fresh `auth_time` check), tenant override via `stepUpTTL`.

Dead end: `components/stepup/StepUpDialog.tsx:128-131`. The identity account opener exists: `lib/identityAccountUrl.ts:40`.

## Impact
Every save is a 2FA ceremony; multi-request saves (UIX-003) prompt once per request. Admins will push to lower the step-up TTL or exempt routes, which weakens the control the backend just added.

## Recommended fix
1. In `stepUp.ts`, keep the elevated credential **in module memory only** with its expiry (`now + min(expires_in, tenant step-up window) − 15 s`). The interceptor attaches it as `Authorization: Bearer` to unsafe requests while it is fresh, so they pass without a prompt. Never write it to storage.
2. Drop it on: expiry, any 401, a `step_up_required` answer while using it (the server's window is shorter), logout, tenant change. On that 403, prompt again (single-flight stays).
3. Show the remaining elevated time subtly (for example a shield in the top nav), so the admin knows why later saves do not prompt.
4. Dead end: when `allowed_methods` is empty, offer "Set up a second factor" that opens the identity account security page (`openIdentityAccount(identityUrl, '/account/security')`).
5. Cancel: reject with a typed `StepUpCancelledError`; the error layer shows nothing (the user chose to cancel) or one neutral toast.

Alternative (backend, not required): a step-up that re-issues the session cookie at acr=2. Keep the frontend change either way, because the Bearer path is what the interceptor already uses.

Preserves: single-flight ceremony, the challenge/verify API, no credential persistence, per-request server enforcement.

## Acceptance criteria
- [ ] Within the step-up window, a second and third write do not prompt.
- [ ] After the window, the next write prompts once.
- [ ] The elevated credential is never in `localStorage`, `sessionStorage` or a cookie set by JS; it is gone after logout.
- [ ] An admin with no factor sees a working link to set one up.
- [ ] Cancelling shows at most one neutral message.

## Tests to add
- `services/api/stepUp.test.ts`: cache honours expiry and skew; cleared on 401 and on logout; concurrent requests share one ceremony.
- `services/api/client.stepup.test.ts`: first 403 prompts and retries; a later unsafe request reuses the credential; a 403 while reusing re-prompts once.
- `StepUpDialog.test.tsx`: empty methods renders the set-up link.

## Related
ARC-001, AUN-021, UIX-003, UIX-012, UIX-019.

## Fix 2026-12-03
- Backend: `POST /mfa/step-up/verify` now also returns `step_up_expires_in` = min(token lifetime, the tenant's step-up window) (`internal/mfa/handler_mfa.go`, `types.go`; `middleware.StepUpTTLSeconds` exported from the former `stepUpTTL`). The console cannot otherwise know the tenant window; `expires_in` is the 15-minute token lifetime, not the step-up window. Additive field; identity is unaffected.
- `services/api/stepUp.ts`: caches the elevated token in module memory with `expiresAt = now + step_up_expires_in − 15 s` (fallback: min(expires_in, 300)). Never stored. `getElevatedToken`/`clearElevatedToken`.
- `services/api/client.ts`: the request interceptor attaches the fresh elevation as `Authorization: Bearer` to unsafe management-plane requests. Cleared on any 401, on a `step_up_required` while reusing (prompts once, single-flight kept), and in `logout()`.
- Cancel: `StepUpCancelledError` → `ApiError` code `step_up_cancelled`; `isSilentError` makes both the global query handler and `useToast().showError` show nothing.
- No-factor dead end: the dialog offers "Set up a second factor", opening `<identityUrl>/account/mfa` in a new tab (noopener).
- Not done (optional item 3): a top-nav indicator of the remaining elevated time.
- Tests: `services/api/stepUp.test.ts` (window and skew, default window, clear, single flight, not in storage), `services/api/client.stepup.test.ts` (one prompt for three writes; a rejected reuse re-prompts once; cancel is silent), `components/stepup/StepUpDialog.test.tsx` (set-up link), Go `TestMFAHandler…/verify step-up service receives request` asserts `"step_up_expires_in":300` for a 900 s token. All fail on the old code.
