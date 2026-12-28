# IDP-057: "Add account" never works: the return address is registered nowhere

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/idp/service_identity_link.go`, `internal/oauth/service_broker.go` |

## Summary
Account → Linked accounts → Add account answered "redirect_uri is not registered for this client" for every provider, on every installation. The page asked the provider to return to itself, an address that no installation registers. Even with it registered here, the provider would have refused it: the console shows one callback address to enter there, and that is another one. The browser tests answered in the place of the server, so none noticed.

## Acceptance criteria
- [x] Connecting uses the sign-in callback, the address that is registered at the provider already. It passes a link on to the account page of the right tenant, with only the code or a known error code.
- [x] The link is still bound to the person who started it, runs out after ten minutes and works once.
- [x] A client may still name its own registered address.
- [x] The page never shows text from the address bar.
