# UIX-357: A device code must be typed with its dash; the approval and sign-out pages speak protocol

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/oauth/validation_device.go`, identity app |

## Summary
- A device shows `VFSV-6Z57`. Typed as `vfsv 6z57` or without the dash it was "not valid" (RFC 8628 §6.1 asks to ignore punctuation).
- The approval page said "auth_req_id not found" and showed two dead buttons.
- A refused sign-out was explained with "The application sent a sign-in request we cannot process", and said that one was still signed in when nobody was.

## Acceptance criteria
- [x] Capitals, spaces and any dash do not matter in a device code.
- [x] The approval page says in plain words that the request is over, and offers no decision then.
- [x] The sign-out page says that nothing was changed.
