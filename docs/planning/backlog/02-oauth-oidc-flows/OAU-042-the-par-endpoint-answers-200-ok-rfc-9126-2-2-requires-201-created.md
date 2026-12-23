# OAU-042: The PAR endpoint answers 200 OK; RFC 9126 §2.2 requires 201 Created

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case P-OAU-64) |
| Mode | Both |
| Component | `internal/oauth/handler_par.go` (success response of `POST /api/v1/oauth/par`) |
| Standard | RFC 9126 §2.2 "the authorization server ... MUST respond with HTTP 201" |
| Found | QA run 2026-12-23, protocol lane |

## Summary
A successful pushed authorization request returns `200` with `{"request_uri":"urn:ietf:params:oauth:request-uri:…","expires_in":90}`. The body is right, the status is not: RFC 9126 §2.2 specifies `201 Created`.

## Evidence
- Case P-OAU-64: valid PAR from a confidential client → status 200.
- No other PAR ticket covers the status (OAU-010, OAU-018 are about consumption and dropped parameters).

## Impact / failure scenario
A PAR client that checks for `201` (some libraries and conformance suites do) treats the push as failed although a request_uri was stored.

## Recommended fix
Write `http.StatusCreated` on success in the PAR handler; keep `Cache-Control: no-store`.

## Acceptance criteria
- [ ] A successful push answers 201 with `request_uri` and `expires_in`.
- [ ] Errors keep the RFC 6749 §5.2 statuses.

## Tests to add
- Remove the `knownBug('<ID>', …)` line from P-OAU-64 in `web/e2e/tests/identity/protocol/par.spec.ts`; relax the other PAR cases' `toBeLessThan(300)` to `toBe(201)`.
