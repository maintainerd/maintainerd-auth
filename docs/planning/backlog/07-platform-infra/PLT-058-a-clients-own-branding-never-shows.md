# PLT-058: An application's own branding never shows on the hosted pages

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (production-mode server behind nginx, K4 smoke test) |
| Mode | Both |
| Component | `internal/branding/repository_branding.go`, `internal/tenant/handler_tenant.go`, `web/identity/src/components/auth/AppBootstrap.tsx` |

## Summary
A client can have its own theme. The read behind it named a column, `settings`, that the table does not have, so it failed each time. The handler dropped the error and answered with the tenant's theme, so nothing pointed at the fault. A unit test required that column to be in the list.

With the read fixed, the theme still went back to the tenant's halfway through: the profile, verification and consent steps carry a `request_id` and no `client_id`.

## Acceptance criteria
- [x] The sign-in and sign-up pages of a client with a theme show that theme.
- [x] It stays through the profile and consent steps. Account pages show the tenant's.
- [x] A failed read is logged.

## Fix 2026-12-26
- The read leaves out `logo_data` and names no other column.
- The page takes the theme of the client it already remembers for its own requests.
- Tests: `TestClientBrandingReachesTheSignInPage` (integration), `AppBootstrap.test.tsx`.
