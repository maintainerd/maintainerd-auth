# UIX-335: An admin without a second factor cannot save sensitive settings and is not told why

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `StepUpDialog` of both apps, `internal/mfa` |

## Summary
Sensitive changes ask for a second factor. For an account that has none, which is every new owner, the server answered "no MFA methods are permitted by tenant policy", the dialog closed, and the form stayed busy until a reload.

## Acceptance criteria
- [x] The server names the case: `no_second_factor`.
- [x] The dialog says so and links to the page that sets one up, and looks again when the person comes back.
- [x] A challenge that fails gives the form back.
