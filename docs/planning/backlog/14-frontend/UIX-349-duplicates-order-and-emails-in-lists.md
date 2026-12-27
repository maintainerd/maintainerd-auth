# UIX-349: A new record is on the last page, users are listed without their email, and duplicate names are worded oddly

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Low |
| Confidence | Confirmed (records with the longest allowed values and duplicates, 2026-12-28) |
| Mode | Both |
| Component | Console lists, conflict messages, `applyServerErrors` |

## Summary
- Users, clients, services, APIs, policies, tenants, webhooks, event routes and IP rules were listed oldest first, so with more than ten the one just created was not on the page.
- The user list showed the username only. Two people called "maya" could not be told apart.
- A taken name said "Billing auth client already exists" for a client called "billing", and an API called "billing-service" put its error on the Service field.

## Acceptance criteria
- [x] These lists start with the newest.
- [x] The user list shows the email under the username.
- [x] "A client named billing already exists", on the name field whatever the name contains.
