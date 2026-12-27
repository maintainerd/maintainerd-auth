# IDP-052: One IP rule locks its author and the whole tenant out

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/secpolicy` IP restriction rules |

## Summary
"Deny" for one's own address, or "Allow" for one other address, was saved without a word. After the session ended nobody of the tenant could sign in, and only the database could undo it.

An exception for administrators, as for the maintenance (TEN-033), would defeat the rule: it exists to stop a stolen administrator password.

## Decision
A change that would shut out the address it comes from is refused, as Okta and GitHub do.

## Acceptance criteria
- [x] Creating, changing, switching on and deleting are refused with 400 when the caller's address was let in before and would not be after; the message names the address.
- [x] Somebody shut out already can repair the rules step by step. Root IT acting on another tenant is not held to that tenant's rules.
- [x] The operator runbook has the way back for older installations.
