# UIX-361: Form errors named fields by their internal key, twice; workload identity said the wrong thing

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | web/console, internal/federation |

## What happened
- Server messages reached people as "Validation failed: Issuer url **issuer_url** must not be…" on every form whose rule lives only on the server, and as "issuer_url is not reachable".
- Workload identity: two federations with the same issuer, audience and subject pattern were refused with "this **name** already exists", under the name field, although the name was free. Several server errors were shown only as a passing message, not on their field.
- The federation page did not say which client its tokens act as. The form said the scope list is "the most this federation may ever grant", but the token always carries every permission of that client on the API.
- The API pickers opened a list narrower than their field. "Remove API from client" had a button that says Delete.

## Fix
Raw keys are spelled as words in every error (`web/platform/src/form/fieldWords.ts`), and a message that is a whole sentence is not prefixed with the field again. The conflict names the real cause and lands on the subject pattern. The page links the client; the texts say that its permissions come along.

## Proof
`fieldWords.test.ts`, `useToast.test.ts`, `WorkloadIdentityHeader.test.tsx`, `service_workload_identity_federation_audit_test.go`; by hand.
