# UIX-003: Saving a client is one request per URI, each step-up gated; a failure after create loses the one-time secret

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Data integrity |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Console |
| Component | `web/console/src/pages/clients/form/ClientAddOrUpdateForm.tsx`, `hooks/useClients.ts`; backend `internal/client` (optional atomic URI write) |
| Standard | OWASP ASVS V2.10 (secrets shown once must not be lost), atomic resource writes |
| Found | Frontend audit 2026-12-03 |

## Summary
Create and edit run the client POST/PUT, then a sequential loop of URI creates, updates and deletes. Since every management write needs step-up, a new SPA with two redirect URIs, one logout URL and one origin costs up to five prompts today (UIX-002). Any failure in the loop (a cancelled prompt, a 400 on one URI) jumps to `catch`, after the client was created and its secret returned, so the "store your secret" panel never shows and the secret is unrecoverable. The client is also left half-configured.

## Evidence
`pages/clients/form/ClientAddOrUpdateForm.tsx`:
- `:575` update, `:598` create, `:602` `issuedCredentials = createdClient.credentials`.
- `:607-650` sequential `mutateAsync` per URI (create, update, delete).
- `:652-657` the reveal panel runs only after every URI write succeeded; `:661` `catch` otherwise.

## Impact
An admin creates a confidential client, cancels or fails the third prompt, gets an error toast, and the client exists with a secret nobody saw. They must rotate it (another step-up) and fix the URIs by hand. Concurrent edits can interleave with the loop (TEN-015).

## Recommended fix
1. Show the secret first: as soon as create returns credentials, set `issuedSecret` and keep it visible whatever happens after; report later URI failures inside that panel ("client created; 1 URI not saved: …").
2. Send URIs in the client create/update body when the backend accepts them (one transaction, one step-up). If it does not yet, add that to the backend (`ClientCreateRequestDto.uris`, replace-set semantics on update) and keep the per-URI routes for the details tab.
3. Until then, rely on UIX-002 so the loop prompts once, and run deletes/creates with `Promise.allSettled` per type to report every failure at once.
4. Clear the secret from the mutation cache when the reveal panel closes.

Preserves: the one-time reveal UX, legacy `origin_uri` conversion, per-type URI capability rules.

## Acceptance criteria
- [ ] A failure in any write after create still shows the secret.
- [ ] With the backend change, a client save is one request.
- [ ] Partial failures list each URI that was not saved.

## Tests to add
- `ClientAddOrUpdateForm.test.tsx`: create succeeds, a URI write rejects → secret panel visible with the failure listed.
- Backend: `TestClientCreate_WithURIs_IsAtomic` (if the body change is taken).

## Related
UIX-002, TEN-015, UIX-016 (form size), UIX-019.

## Fix 2026-12-03
- Backend: new `PUT /clients/{client_uuid}/uris` (`ClientHandler.ReplaceURIs`, `clientService.ReplaceURIs`): replaces the URI set per type in one transaction. Body `{redirect_uri?, logout_uri?, cors_origin_uri?}`; an absent type is untouched, `[]` clears it; listed rows keep their id; a `cors_origin_uri` replace also drops legacy `origin_uri` rows (what the console already did). Each URI goes through `validateClientURIWrite`, so one bad entry rolls back everything; system clients refused. Guard: `client:uri:create` + `update` + `delete` (all three; `PermissionMiddleware` is any-of, so it is chained three times) + `RequireStepUp`. Documented in `docs/openapi.yaml`; route golden regenerated (one added line, no guard lost).
- Why not URIs in the client create/update body: `Create`/`Update` take 17–18 positional arguments with ~50 service-test call sites; the replace endpoint gives the same guarantees that matter (URI set atomic, one prompt thanks to UIX-002, secret never lost) with a far smaller change. A client save is therefore 2 requests, not 1.
- Console (`ClientAddOrUpdateForm.tsx`): the per-URI create/update/delete loop is replaced by one `useReplaceClientUris` call. The secret panel is set as soon as create returns; a later URI failure is listed in that panel. A create without a secret whose URI write fails goes to `/clients/<id>/edit` with an error (no duplicate create on resubmit). "I have stored these credentials" resets the create mutation, dropping the plaintext from the cache. `CreateClientRequest`/`UpdateClientRequest.domain` is optional (TEN-014), fixing two pre-existing tsc errors; the stale "Domain is required" assertion was removed.
- Tests: Go `TestClientService_ReplaceURIs` (keep/create/delete, unlisted type untouched, legacy origin dropped, duplicate once, empty clears, invalid URI rolls back, unknown type, system client, other tenant), `TestClientHandler_ReplaceURIs` (401s, 400s, service errors, absent vs empty types); e2e `TestClientURIs_ReplaceIsAtomic`; vitest `ClientAddOrUpdateForm.test.tsx` (one replace write, secret survives a URI failure, no-secret failure goes to edit). The form tests fail on the old code (secret hidden on failure).
