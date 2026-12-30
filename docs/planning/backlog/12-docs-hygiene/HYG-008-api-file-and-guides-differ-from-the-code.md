# HYG-008: The API file and guides differ from the code

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Docs |
| Severity | Medium |
| Confidence | Confirmed (every request type compared with the API file, 2026-12-30) |
| Mode | Both |
| Component | docs |

## Problem

Found while writing the website from `docs/openapi.yaml`:

- 18 of 22 request types had other fields than the server reads. `/reset-password` asked for `password` (it is `new_password`, and the token comes from the link). SMS sign-in asked for `client_id` in the body (it is in the address). Applications, sign-in providers and webhooks lacked up to nine fields, and new users had two that do not exist.
- `secret-management.md` did not list `CAPTCHA_SECRET` and `RABBITMQ_URL`.
- The README said "any standards-compliant IdP". The console connects the named ones, any SAML 2.0 provider and another maintainerd.
- The picture of a user in the README showed a grey dot beside "Active".

## Change

The API file, the guide, the README and its picture say what the product does.

## Tests

`TestOpenAPIRequestsMatchTheCode` compares the fields of 22 requests with the types that read them.
