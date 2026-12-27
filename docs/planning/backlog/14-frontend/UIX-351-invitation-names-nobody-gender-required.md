# UIX-351: An invitation does not say who invites, and signing up demands a gender

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Low |
| Confidence | Confirmed (hands-on test of an invitation, 2026-12-28) |
| Mode | Both |
| Component | `user:invite` email template, profile step |

## Summary
The email said "Admin has invited you to join our organization", with "Admin" fixed in the template, so it looked like spam. The profile step after signing up could not be finished without choosing a gender, which nothing uses. Data that is not needed should not be demanded (GDPR Art. 5(1)(c)); the account page and the console never required it.

## Acceptance criteria
- [x] The email names the tenant, and templates can use `{{.Organization}}`. Tenants that exist keep their stored template until it is edited or restored.
- [x] Gender is optional in the profile step.
