# UIX-259: The first-run wizard's admin step always fails: the console sends the email as the username and the server refuses "@"

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by hand against an empty database on 2026-12-23, and by Playwright, cases C-SET-21 and C-SET-47) |
| Mode | Both |
| Component | `web/console/src/hooks/useSetup.ts:108-113` (`username: data.email`), `internal/setup/validation_setup.go:136-141` (username `^[a-zA-Z0-9_\-\.]+$`, 3 to 50 characters) |
| Standard | A fresh install can be set up from the console (inventory §1, lead 1) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
The admin form collects an email and a password, and `createAdminAccount` sends `username = email` and `fullname = <local part>`. The server's username rule has no `@`, so `POST /setup/create_admin` answers 400 "Username contains invalid characters" for every email. The wizard shows a toast ("Validation failed: Username Username contains invalid characters") and no field error; setup can never be completed from the UI.

## Evidence
- Manual run on an empty database with the real stack: `POST /api/v1/setup/create_admin {"username":"admin@wiz.test","fullname":"admin",…}` → `400 {"details":{"username":"Username contains invalid characters"}}`; the page stays on /setup/admin with the toast above.
- Case C-SET-21 (stubbed status) asserts the username the console sends against the server's rule and fails today; C-SET-47 pins the server rule (`a@b.test` → 400).
- Only a script that calls the API with a hand-made username (as `global-setup.ts` does) can finish setup.

## Impact / failure scenario
A new deployment that follows the documented first-run path cannot create its first administrator.

## Recommended fix
Derive a valid username (the local part with invalid characters replaced, made unique if needed), or let the person choose one on the form, or relax the server rule to allow an email as the username. Show a server field error on the field it names.

## Acceptance criteria
- [ ] The admin step succeeds for a normal email and lands signed-in on the dashboard.
- [ ] Case C-SET-21 passes without `knownBug`; a real empty-database wizard case (C-SET-92) is added.

## Tests to add
- Console: `useSetup.test.ts` for the derived username; a Playwright project with its own empty database for the wizard end to end. Remove the `knownBug('UIX-259', …)` line from C-SET-21 in `web/e2e/tests/console/setup/wizard.spec.ts`.

## Fix
Already fixed on main: the console sends the email without a username and the server derives one (AUN-023, `CreateAdminRequestDTO.Username` optional). Vitest: `useSetup.test.tsx` pins that no username is sent; the `knownBug` marker is removed and C-SET-21 asserts the new behaviour (a real empty-database wizard case, C-SET-92, still needs its own Playwright project).
