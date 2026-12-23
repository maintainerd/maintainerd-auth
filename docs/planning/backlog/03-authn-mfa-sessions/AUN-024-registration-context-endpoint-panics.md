# AUN-024: `GET /registration_context` panics with a nil dereference and answers 500 to every request

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `internal/authn/handler_registration_context.go:50` (via `RegistrationContextService.Get`), wiring in `internal/app/services.go:735` |
| Standard | Registration-flow links load their requirements (docs/qa/README.md case A) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
Every call to the public `GET /registration_context` (with or without `registration_flow`, valid or unknown client) ends in a recovered panic and a 500. The sign-up form calls it for every link that names a registration flow, so required fields and the flow's verification setting never load.

## Evidence
- `GET /api/v1/registration_context?client_id=<client>&registration_flow=<flow>` for a flow created through `POST /registration_flows` → 500 `{"error":"Internal server error"}`; `.stack/server.log` carries `panic recovered … runtime error: invalid memory address or nil pointer dereference`, first project frame `internal/authn/handler_registration_context.go:50`.
- Case I-SGN-22 asserts the 200 and the `required_fields`.

## Impact / failure scenario
Registration-flow links (the console's "Registration Link" card) cannot render their form correctly: the page shows the "requirements unconfirmed" warning, and a link to an inactive or unknown flow is never reported as invalid (the invalid-link page needs the 404).

## Recommended fix
Find the nil collaborator (the service built in `internal/app/services.go` is handed `r.securitySettingRepo` and the adapters; one of them is nil in the server wiring) and add a wiring test that calls the handler through the real router.

## Acceptance criteria
- [ ] The endpoint answers 200 for an active flow, 404 for an unknown or inactive one.
- [ ] Case I-SGN-22 passes without `knownBug`.

## Tests to add
- Remove `knownBug('AUN-024', …)` from I-SGN-22 in `web/e2e/tests/identity/registration/signup.spec.ts`; the cases that stub the context (I-SGN-04, 06, 10) can then read the real one.

## Fix 2026-12-23
- The server bundle (`App.ServerApplication`) dropped `RegistrationContextService`, so the handler held a nil service. It is copied now.
- Tests: `TestServerApplication_CarriesRegistrationContextService`; the handler's branch tests (400, 404, 500, 200, no-store) already cover each branch. I-SGN-22 no longer carries `knownBug`.
