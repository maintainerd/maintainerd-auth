# IDP-044: Another user's profile answers 403 "profile does not belong to user" while a missing one answers 404

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-09) |
| Mode | Both |
| Component | `internal/user/service_profile.go:366,435,552,654` (`apperror.NewForbidden("profile does not belong to user")`); `handler_profile_picture.go` answers 404 for the same case |
| Standard | A resource the caller does not own answers 404, never 403 (docs/qa/README.md case I) |
| Found | QA run 2026-12-23, identity Account and profile lane |

## Summary
GET, PUT, set-default and DELETE on `/profiles/{uuid}` of ANOTHER user answer 403 with the reason "profile does not belong to user". A UUID nobody owns answers 404 "profile not found", and DELETE `/profiles/{uuid}/picture` of another user's profile answers 404. The status code tells a caller which profile UUIDs exist.

## Evidence
- Case I-ACC-09: user B calls `GET /api/v1/profiles/<A's uuid>` → 403; the same call with a random UUID → 404.
- `PUT /profiles/<A>`, `PUT /profiles/<A>/set-default`, `DELETE /profiles/<A>` → 403; `DELETE /profiles/<A>/picture` → 404 (inconsistent inside one resource).

## Impact / failure scenario
Profile UUIDs are random v4, so enumeration is impractical, but the contract of the isolation rule is broken and the picture route already shows the intended behaviour.

## Recommended fix
Map the ownership miss to `apperror.NewNotFound("profile")` in all four service methods (look the profile up by uuid AND user id).

## Acceptance criteria
- [ ] Another user's profile answers 404 on GET, PUT, set-default and DELETE, with the same body as a missing one.
- [ ] Case I-ACC-09 passes without `knownBug`.

## Tests to add
- Go: service tests for the four methods with a foreign profile (expect NotFound). Remove the `knownBug('IDP-044', …)` line from case I-ACC-09 in `web/e2e/tests/identity/account/profiles.spec.ts`.
