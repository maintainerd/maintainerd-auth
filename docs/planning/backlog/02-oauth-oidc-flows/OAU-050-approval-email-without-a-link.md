# OAU-050: The email that asks to approve a sign-in has no link

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/oauth/service_ciba.go`, migration 085 |

## Summary
A client may ask a person to approve a sign-in on another device (CIBA). The person gets an email: "approve or deny this request in your authenticator app or the login portal". There is no such app, and the portal has no list of requests. The page that answers a request exists, but nothing led there, so no request could be answered. A failure to send the email left no trace either.

## Acceptance criteria
- [x] The email links to the request (`{{.ApproveURL}}`), on the tenant's own address, and says to deny what one did not start.
- [x] Migration 085 adds the link to the templates of existing tenants. A template with other wording stays as it is. The cache holds the old one for up to 15 minutes.
- [x] An email that cannot be sent is logged.
