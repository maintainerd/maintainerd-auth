# UIX-358: Providers are named after their type, and a first sign-in asks for the name again

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | identity app, `internal/idp`, provider pages of the console |

## Summary
- A provider "Acme staff" of the type Maintainerd was called "Maintainerd" where accounts are linked, looked like the built-in account in the list, and could not be disconnected there. A second provider of one type could not be connected.
- The first sign-in with a provider asked for first and last name, which the provider had just sent.
- One click disconnected an account, without a question.
- The console showed the scopes as `["openid","profile"]` and explained a form with "stored as dedicated provider fields".

## Acceptance criteria
- [x] `GET /account/identities` and the pending link carry `provider_name`; `is_default` marks the built-in provider only.
- [x] The profile step starts with the provider's name for the person.
- [x] Disconnecting asks first.
- [x] Scopes are a list, the form text speaks to people.
