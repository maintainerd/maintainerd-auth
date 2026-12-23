# PLT-049: Rotating a webhook's signing secret returns no secret, so the new one can never be read

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, cases C-WHK-31 and C-WHK-36; code read in `service_endpoint.go`) |
| Mode | Both |
| Component | `internal/webhook/service_endpoint.go:236-262` (`Update` generates `rawSecret` and stores it encrypted but does not put it in the result), `handler_endpoint.go` (`toWebhookEndpointResponseDTO`) |
| Standard | The new secret is shown once, when it is created (create does this) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
`PUT /webhook-endpoints/{id}` with `rotate_secret: true` replaces the stored secret and answers without a `signing_secret`. The console's "Rotate signing secret" switch expects one (`updated.signing_secret`) to show on the one-time secret page; it never arrives, so the page is skipped and the secret is lost: the receiver cannot be updated and every delivery signed with the new secret fails verification.

## Evidence
- Case C-WHK-31: edit a webhook, turn on Rotate signing secret, Update Webhook → "Webhook updated successfully", but no secret page.
- Direct request: `PUT … {"rotate_secret":true,…}` → 200 and the data has no `signing_secret` (create returns it).

## Impact / failure scenario
A rotation (done after a leak) cuts the integration off, and the only fix is to delete and recreate the endpoint.

## Recommended fix
Return the raw secret from `Update` when `rotateSecret` is true (the way `Create` does) and have the handler include it in the response once.

## Acceptance criteria
- [x] The PUT response carries `signing_secret` when `rotate_secret` is true, and only then.
- [x] The console shows the one-time secret page after a rotation.
- [x] Cases C-WHK-31 and C-WHK-36 pass without `knownBug`.

## Tests to add
- Go: service test (rotate returns a 48-character secret that differs from the old one).
- Remove the `knownBug('PLT-049', …)` lines from `web/e2e/tests/console/webhooks/form.spec.ts`.
