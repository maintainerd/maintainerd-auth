# QA: end-to-end test plan

maintainerd-auth has to be shown production-ready before the maintainerd core is built on it. This plan does that case by case, in a real browser against the real stack:

- console first-run setup;
- every console area and its configuration;
- the identity app, where users manage their own accounts;
- the OAuth/OIDC protocol surface.

Every case is recorded, and every run's report is committed.

| Document | What it holds |
|---|---|
| [inventory.md](inventory.md) | Every console and identity route, form (fields, validation, server rule), action and public endpoint, derived from the code |
| This file | The case taxonomy, the per-area checklists, the harness and the report format |
| [reports/](reports/) | One folder per run: `summary.md`, `summary.json`, the Playwright HTML report |
| [`web/e2e`](../../web/e2e/README.md) | The Playwright suite and the harness (`lib/qa`) |
| [Backlog](../planning/backlog/README.md) | Where a case that finds a bug files its ticket |

## Case taxonomy

Every form and every action in the inventory is tested against each of these. A case that cannot apply is marked ➖ with a reason in the area's table (for example, a read-only page has no double submit).

| Code | Case | What passes |
|---|---|---|
| **A** | Happy path | The write succeeds, the UI confirms it (toast, URL, badge), and the API returns exactly what was entered. Side effects are checked where they matter: a suspended or deleted user cannot sign in, a role grants access. |
| **B** | Required fields empty | Each required field shows its own message, the error summary counts them, the fields are `aria-invalid`, and **no request is sent** (`expectNoWrite`). |
| **C** | Invalid formats | Each format rule (email, phone, URL, slug, pattern, enum) shows its message; no request. |
| **D** | Boundary lengths | min-1, min, max, max+1, unicode, whitespace-only, leading/trailing spaces. Accepted values are also saved by the server, so the client and server limits are both checked. Limits that come from tenant config (password policy) are read from the API, not hard-coded. |
| **E** | Duplicates and uniqueness | A duplicate is refused **on the field** (not only a toast) with a 409; case and tenant scope of uniqueness are asserted. |
| **F** | Double submit and rapid re-click | A double click on every submit and confirm button sends **exactly one** write (`expectExactlyOneWrite`), and the server holds one record. |
| **G** | Server error surfaced | The write is answered with a 500 (`page.route`) or a real 4xx: the user sees the message, the form keeps its values, buttons are re-enabled, nothing claims success. |
| **H** | Permission denied for a lesser role | A user whose role lacks the permission is not offered the control, gets "You don't have access" on the route, and the server answers 403 to the same request sent from their browser (`pageFetch`). Self-escalation is tried. |
| **I** | Cross-tenant isolation | A second tenant's resource answers 404 (never 403, never data) for reads and writes, is absent from lists and search, and uniqueness is per tenant. |
| **J** | Browser back/refresh mid-flow | Reload and Back on a dirty form prompt first; nothing is written by a reload or by Back after a submit; filters and tabs survive a reload. |
| **K** | Keyboard only and axe | The flow completes without a pointer, focus order is logical and focus is never lost; an axe scan (WCAG 2.1 A/AA) of every page state and dialog has no violations (`expectAccessible`). |
| **L** | Translation keys never raw | No `area.screen.element` key and no unformatted ICU placeholder anywhere on screen, including toasts and error states (`expectNoRawTranslationKeys`). |

### Case ids and statuses

A case id is `<app>-<AREA>-<NN>`: `C-` console, `I-` identity, `P-` protocol (OAuth/OIDC endpoints), then the area code from the tables below. A spec's test title starts with its case id; the report groups and sorts by it.

| Status | Meaning |
|---|---|
| ✅ | Passes |
| ❌ | Fails on a filed ticket: the test calls `knownBug('<ticket>', …)` and links it |
| ⬜ | Not written yet |
| ➖ | Does not apply (reason in the row) |

## Harness

All of it lives in `web/e2e`; [its README](../../web/e2e/README.md) has the stack recipe. An area lane adds a folder and touches no shared file:

```
web/e2e/tests/console/<area>/*.spec.ts     console areas
web/e2e/tests/identity/<area>/*.spec.ts    identity areas and protocol
web/e2e/tests/<app>/<area>/<area>.ts       the area's own page helpers (optional)
```

Specs import from `lib/qa`:

| Import | From | What it does |
|---|---|---|
| `test`, `expect` | `lib/qa/fixtures` | Playwright's test with the fixtures below; each test acts from its own client IP |
| `operator` (worker fixture) | `lib/qa/fixtures` | A super-admin from global setup's pool, signed in with TOTP (acr=2, renewed inside the step-up window). `operator.api(method, url, body)` returns `data`; `operator.raw(…)` returns the response for status checks; plus `user()`, `readyUser()`, `role(permissions)`, `tenant()`, `userInTenant()`, `getUser()`, `findUsers()`, `userRoles()`, `superAdminRole()` |
| `admin` | `lib/qa/fixtures` | A fresh super-admin with TOTP, for signing in to the console (acr=2, so step-up never interrupts) |
| `lesserUser` | `lib/qa/fixtures` | A fresh user whose only role holds `user:read` (case H). Other permission sets: `operator.role([...])` + `readyUser({ roleIds })` |
| `seedUser(opts)`, `readyUser(opts)` | `lib/qa/fixtures` | A plain user as an admin creates one / a user who has signed in (password changed, profile, optional TOTP) |
| `otherTenant` | `lib/qa/fixtures` | A fresh second tenant with one user in it (case I) |
| `signInToConsole(page, user)` | `lib/qa/fixtures` | Hosted-login sign-in, TOTP when enrolled; lands on `/dashboard` |
| `toast(page, text)` | `lib/qa/fixtures` | The first toast matching `text` |
| `pageFetch(page, method, url, body)` | `lib/qa/fixtures` | A request from the page with the session cookie and CSRF header, as a crafted request from that browser would be (cases H, I) |
| `uniqueName(prefix)`, `uniquePhone()` | `lib/qa/fixtures` | Values no other test or run uses |
| `knownBug(ticket, summary)` | `lib/qa/fixtures` | Marks the case as failing on a filed ticket (see below) |
| `expectExactlyOneWrite(page, {method, path}, act, settled)` | `lib/qa/writes` | Runs `act`, waits for the write's response and for `settled`, asserts one matching request left the browser; returns the response (case F) |
| `expectNoWrite(page, match, act, settled)`, `rapidClick(locator)` | `lib/qa/writes` | No matching request at all (cases B, J); a double click with no pause |
| `expectAccessible(page, label, opts)` | `lib/qa/a11y` | axe with WCAG 2.1 A/AA tags after animations finish; `include`, `exclude`, `disableRules` (needs a `reason` naming a ticket); attaches the result (case K) |
| `expectNoRawTranslationKeys(page, label)` | `lib/qa/i18n` | Scans visible text and `aria-label`/`placeholder`/`title`/`alt` for `<area>.<key>` (areas read from both apps' `locales/en`) and raw ICU placeholders (case L) |

Rules every spec keeps (also enforced by `npm run lint`):

- **Each test seeds its own data** through the API with unique names. Never depend on another test, on order, or on global-setup's users (they belong to the older specs).
- **No sleeps.** Wait for a URL, a role, a response, or a state (`toBeHidden`, `toHaveValue`). `waitForTimeout` and `networkidle` fail lint.
- Query by role and label. A CSS selector is allowed only to exclude a node from axe with a ticket.
- Stub a server error with `page.route` only for the write under test; everything else hits the real backend.
- Assert the outcome in the API too (`operator.getUser`, `findUsers`), not only on screen.

### Known bugs

When a case finds a bug: file a ticket in `docs/planning/backlog/<area>/` (the [ticket format](../contributing/working-on-the-backlog.md), next free id, `python3 docs/planning/backlog/_tools/build_index.py`), keep the test asserting the **correct** behaviour, and add `knownBug('<ID>', '<one line>')` as its first line. The suite stays green while the bug is open, the report counts the case as ❌ with the ticket, and the test fails ("expected to fail, but passed") as soon as the bug is fixed, which is the reminder to delete the line and close the ticket. One bug gets one ticket; when it hurts other scans (a global contrast issue), exclude the node there with the ticket as the reason instead of marking those cases.

Product code is never changed in a QA pull request.

## Reports

```bash
cd web/e2e
npm run qa:report                          # the whole suite
npm run qa:report -- tests/console/users   # one area
QA_REPORT_DATE=2026-12-06 npm run qa:report -- tests/console/users
```

`qa:report` (`scripts/qa-report.mjs`) runs Playwright with `QA_REPORT_DIR=docs/qa/reports/<date>`, which switches the config to the report mode: one retry (so flakiness is visible), screenshots on failure, no traces. It writes:

| File | Content |
|---|---|
| `reports/<date>/summary.md` | Pass, ❌ known bug, 💥 unexpected failure, ⚠️ flaky and ❓ fixed-but-still-marked counts per area, the tickets with links, one row per case, and the first lines of every unexpected failure |
| `reports/<date>/summary.json` | The same per case: `area`, `id`, `title`, `file`, `outcome`, `durationMs`, `tickets`, `error` |
| `reports/<date>/html/` | Playwright's HTML report (`npx playwright show-report docs/qa/reports/<date>/html`) |

The area is the folder under `tests/<app>/`; specs directly under `tests/<app>/` (written before this plan) count as `<app>/other`. A run that ends with 💥 or ⚠️ is not committed as a result: fix the spec or file the bug, then run again. Commit the report folder with the specs it covers.

## Area checklists

Status today: **console Users** is the reference area, written to the full taxonomy and run on 2026-12-06 ([report](reports/2026-12-06/summary.md)). Every other area has its checklist below at the taxonomy level, with ⬜ until its lane writes the cases; the lane expands each row into one case per form or action of its [inventory](inventory.md) section, as Users does.

### Console › Users (`C-USR`) — reference area

[Inventory §8](inventory.md#c8) · specs in [`web/e2e/tests/console/users/`](../../web/e2e/tests/console/users/) · 72 cases: 58 ✅, 14 ❌ on 13 tickets (run 2026-12-06).

Scope: create, edit, status, delete and roles, the listing, and the access rules around them. The other details tabs (profiles, identities, MFA, sessions, consents, trusted devices) are scanned for axe and raw keys in C-USR-64; their write actions belong to the Sessions, MFA and Consent rows below and to a follow-up Users pass.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-USR-01 | A | Create with username, email, phone, status Pending, password and a metadata pair | Toast "User created successfully", back on /users; API returns every field as entered | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-02 | B | Submit the empty create form | Inline "… is required" on Username, Email, Password; summary "3 fields need attention"; `aria-invalid`; no POST | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-03 | C | Username `has@sign`, email `not-an-email`, phone `12`, password under the policy minimum | One inline error per field, summary "4 fields need attention", no POST | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-04 | D | Username of 2, 3, 50, 51 characters, `józef`, `   `, ` padded `; email of 255 and of 73 characters | 2/51/unicode/whitespace refused with the rule's message; 3 and 50 accepted; email >254 refused | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-05 | D | Create users with 3- and 50-character usernames | Both saved by the server | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-06 | D | Password of min-1, min, max, max+1 characters (tenant policy, read from the API) | min-1 and max+1 refused with the policy numbers; min and max accepted | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-07 | E | Create with an existing username | One POST answers 409; error on Username; still on the form; still one such user | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-08 | E | Create with an existing email | 409; error on Email | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-09 | E | Create `QA-CASE-…` when `qa-case-…` exists | Refused on Username; usernames are case-insensitive | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-10 | F | Double click Create User | Exactly one POST; one user | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-11 | G, L | POST answers 500 (stubbed) | Error toast; form keeps its values and is re-enabled; no raw keys | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-12 | G | A password every client rule allows but the server refuses (common/breached) | Server's reason on the Password field; still on the form | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-13 | J | Fill half the form, reload | `beforeunload` prompt; after reload the form is empty; nothing created | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-14 | J | Cancel/Back with edits → Keep editing, then Discard; create, then browser Back | Prompt keeps or drops the edit; Back after create shows an empty form and sends no POST | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-15 | K | Tab through Username → Email → country → Phone → Status → Password, Enter | Focus order as listed; Enter submits; user created | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-16 | K, L | axe and raw-key scan on the empty form and with every error shown | No violations; no raw keys | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ❌ [UIX-214](../planning/backlog/14-frontend/UIX-214-phone-country-picker-has-no-accessible-name.md) |
| C-USR-17 | A | Create with a phone typed in the national format | Stored as E.164 (`+1…`) | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ❌ [UIX-212](../planning/backlog/14-frontend/UIX-212-console-phone-field-stores-display-format-not-e164.md) |
| C-USR-18 | C | Type `Department` as a metadata key | Key becomes `department`; saved under that key | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ❌ [UIX-213](../planning/backlog/14-frontend/UIX-213-metadata-key-input-drops-capital-letters.md) |
| C-USR-19 | K | Open Status with Enter, ArrowDown, Enter | Value changes; focus stays on Status; Tab moves to Password | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ❌ [UIX-221](../planning/backlog/14-frontend/UIX-221-keyboard-select-drops-focus-to-body.md) |
| C-USR-20 | A | Details → Edit: change email, status, add metadata, Update User | Toast; back on the details page; API shows the edit; existing metadata kept | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-21 | B | Edit: no Password field; empty Username and Email | Required errors; no PUT | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-22 | C, D | Edit: 51-character username, `two@@signs.test` | Max and format errors; no PUT | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-23 | E | Edit: another user's username, then email | 409 on Username, then error on Email; user unchanged | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-24 | F | Double click Update User | Exactly one PUT | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-25 | G | PUT answers 500 (stubbed) | Error toast; the edit stays in the form | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-26 | G, L | Open /users/<unknown uuid>/edit and /users/not-a-uuid | "User not found" state, no crash, no raw keys | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-27 | J | Back with unsaved edit → Keep editing; save; reload; Cancel | Prompt only while dirty; reload shows the saved value | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-28 | K | Keyboard: Tab to Email, replace, Enter | Saved | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-29 | K, L | axe and raw-key scan on the edit form and the discard dialog | No violations; no raw keys | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ✅ |
| C-USR-80 | A | Edit a user with a phone, clear the phone, Update User | Saved without a phone | [edit.spec.ts](../../web/e2e/tests/console/users/edit.spec.ts) | ❌ [UIX-222](../planning/backlog/14-frontend/UIX-222-optional-phone-cannot-be-removed.md) |
| C-USR-30 | A | Row ⋯ → Deactivate User → confirm | Dialog explains the effect; toast; row shows inactive; API inactive | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ✅ |
| C-USR-31 | A | Open the row menu for an active, inactive, suspended and pending user | Only valid transitions offered (active: Deactivate/Suspend; others: Activate) | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ✅ |
| C-USR-32 | A | Details ⋮ → Suspend, then Activate | Suspended user's password sign-in is refused; works again after Activate | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ✅ |
| C-USR-33 | A, L | Details ⋮ → Activate on a suspended user | Dialog uses the suspended-user copy | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ❌ [UIX-216](../planning/backlog/14-frontend/UIX-216-user-details-activate-copy-ignores-current-status.md) |
| C-USR-34 | F | Double click the Suspend confirm | Exactly one PATCH | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ✅ |
| C-USR-35 | J | Cancel, then Escape, on the confirm dialog | No PATCH; status unchanged | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ✅ |
| C-USR-36 | G | PATCH answers 500 (stubbed) | Error toast; no success toast; badge still active | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ✅ |
| C-USR-37 | K | Keyboard: row menu → Suspend User → confirm with Enter | Suspended | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ✅ |
| C-USR-38 | K, L | axe and raw-key scan on the confirm dialog and the toast | No violations; no raw keys | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ✅ |
| C-USR-40 | A | Details ⋮ → Delete User; wrong name, then the right name; Delete | Button disabled until the name matches; toast; /users; API 404; not listed | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ✅ |
| C-USR-41 | A | Delete from the row; open Show › deleted | Deleted user listed there with Request Erasure only | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ❌ [IDP-036](../planning/backlog/06-idp-users-privacy/IDP-036-deleted-users-listing-is-always-empty.md) |
| C-USR-42 | F | Double click Delete | Exactly one DELETE | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ❌ [UIX-219](../planning/backlog/14-frontend/UIX-219-confirm-buttons-accept-a-second-click-in-flight.md) |
| C-USR-43 | J | Type the name, Cancel | No DELETE; user still there | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ✅ |
| C-USR-44 | G | DELETE answers 500 (stubbed) | Error toast; still on the details page | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ✅ |
| C-USR-45 | A | Delete a user who has signed in before | Their password sign-in is refused | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ✅ |
| C-USR-46 | H | Signed-in admin deletes their own account | Refused (400); account and session kept | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ❌ [IDP-037](../planning/backlog/06-idp-users-privacy/IDP-037-admin-can-delete-their-own-account.md) |
| C-USR-47 | K | Keyboard: type the name, Tab to Delete, Enter | Deleted | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ✅ |
| C-USR-48 | K, L | axe and raw-key scan on the delete dialog | No violations; no raw keys | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ✅ |
| C-USR-50 | A | Roles tab → Assign Role → search → tick → Assign Roles | "1 role assigned successfully"; listed; API has it | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-51 | B | Open the dialog with nothing ticked; search a held role | Assign disabled; held roles not offered | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-52 | F | Double click Assign Roles | Exactly one POST | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ❌ [UIX-219](../planning/backlog/14-frontend/UIX-219-confirm-buttons-accept-a-second-click-in-flight.md) |
| C-USR-53 | A, F | Row ⋯ → Remove from User → double click Remove | One DELETE; toast; gone; the role itself still exists | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-54 | D, G | Select All with 11+ roles on offer (server allows 10 per request) | One POST answers 400; the refusal is shown; dialog stays; nothing assigned | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-55 | G | POST answers 500 (stubbed) | Error toast; selection kept | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-56 | I | API: assign another tenant's role | 400/404; not assigned | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-57 | K | Keyboard: open dialog, type search, Space on the checkbox, Enter on Assign | Assigned | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-58 | K, L | axe and raw-key scan on the Roles tab and the dialog | No violations; no raw keys | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ❌ [UIX-220](../planning/backlog/14-frontend/UIX-220-user-role-rows-nest-a-button-inside-a-button.md) |
| C-USR-59 | J | Tick a role, Cancel | No POST | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-60 | A | Search by username, email, national phone; then a miss | One row each; empty state; no raw keys | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-61 | A, J | Filter Status = suspended; reload | Only suspended users; filter kept after reload | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-62 | J | Open a row, browser Back | Same filtered list URL and row | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-63 | L | A suspended user in the list and on the details page | Status shown as catalog copy ("Suspended") | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ❌ [UIX-218](../planning/backlog/14-frontend/UIX-218-status-badges-print-the-api-enum.md) |
| C-USR-64 | K, L | axe and raw-key scan on /users, the row menu and all nine details tabs | No violations; no raw keys | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-65 | K | Tab from search to New User, Enter | Opens /users/create | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-70 | H | Sign in as a `user:read`-only admin; open /users, /users/create, /users/:id/edit | List visible, no New User; create and edit show "You don't have access" | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-71 | H | Same admin opens a row menu | Only View Details offered | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ❌ [UIX-217](../planning/backlog/14-frontend/UIX-217-user-menus-offer-actions-the-role-cannot-perform.md) |
| C-USR-72 | H | Same admin's browser sends create, update, status, delete, assign | Every write 403; nothing changes | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-73 | H | Same admin assigns super-admin to themselves | 403; not assigned | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-75 | K | axe scan of the top bar | No violations | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ❌ [UIX-215](../planning/backlog/14-frontend/UIX-215-top-bar-search-shortcut-hint-fails-contrast.md) |
| C-USR-76 | I | Open another tenant's user: details, edit, search | "User not found"; not in search | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-77 | I | Browser sends GET/PUT/PATCH/POST roles/DELETE for another tenant's user | All 404; that user unchanged | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-78 | I, E | Create a user with another tenant's username | 201: uniqueness is per tenant | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |

### Console › Setup (`C-SET`)

[Inventory](inventory.md#c1) · specs go in `web/e2e/tests/console/setup/` · status: not written yet. Existing coverage: global-setup.ts runs setup through the API only, so the UI wizard needs its own empty-database project.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-SET-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/setup/` | ⬜ |
| C-SET-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/setup/` | ⬜ |
| C-SET-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/setup/` | ⬜ |
| C-SET-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/setup/` | ⬜ |
| C-SET-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/setup/` | ⬜ |
| C-SET-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/setup/` | ⬜ |
| C-SET-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/setup/` | ⬜ |
| C-SET-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/setup/` | ⬜ |
| C-SET-09 | I | — | — | — | ➖ single tenant exists at setup |
| C-SET-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/setup/` | ⬜ |
| C-SET-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/setup/` | ⬜ |
| C-SET-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/setup/` | ⬜ |
| C-SET-13 | A | First-run wizard on an empty database: tenant, then admin, through the UI with `SETUP_BOOTSTRAP_TOKEN` | Lands signed-in on the dashboard; setup endpoints then refuse | `tests/console/setup/` | ⬜ |
| C-SET-14 | H | Setup routes after setup, and with a wrong bootstrap token | Refused; nothing created | `tests/console/setup/` | ⬜ |

### Console › Tenants (`C-TEN`)

[Inventory](inventory.md#c2) · specs go in `web/e2e/tests/console/tenants/` · status: not written yet. Existing coverage: suspended-tenant.spec.ts (a suspended tenant cannot be signed in to).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-TEN-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/tenants/` | ⬜ |
| C-TEN-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/tenants/` | ⬜ |
| C-TEN-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/tenants/` | ⬜ |
| C-TEN-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/tenants/` | ⬜ |
| C-TEN-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/tenants/` | ⬜ |
| C-TEN-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/tenants/` | ⬜ |
| C-TEN-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/tenants/` | ⬜ |
| C-TEN-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/tenants/` | ⬜ |
| C-TEN-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/tenants/` | ⬜ |
| C-TEN-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/tenants/` | ⬜ |
| C-TEN-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/tenants/` | ⬜ |
| C-TEN-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/tenants/` | ⬜ |
| C-TEN-13 | A | Members: add, change role, invite, transfer ownership | As inventory | `tests/console/tenants/` | ⬜ |
| C-TEN-14 | H | A regular tenant's console has no Tenants area (root only) | Route refused | `tests/console/tenants/` | ⬜ |

### Console › Clients (`C-CLI`)

[Inventory](inventory.md#c3) · specs go in `web/e2e/tests/console/clients/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-CLI-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/clients/` | ⬜ |
| C-CLI-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/clients/` | ⬜ |
| C-CLI-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/clients/` | ⬜ |
| C-CLI-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/clients/` | ⬜ |
| C-CLI-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/clients/` | ⬜ |
| C-CLI-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/clients/` | ⬜ |
| C-CLI-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/clients/` | ⬜ |
| C-CLI-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/clients/` | ⬜ |
| C-CLI-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/clients/` | ⬜ |
| C-CLI-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/clients/` | ⬜ |
| C-CLI-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/clients/` | ⬜ |
| C-CLI-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/clients/` | ⬜ |
| C-CLI-13 | A | URIs, IdP connections, APIs and permissions, roles, secret rotation (shown once) | As inventory; secret never readable again | `tests/console/clients/` | ⬜ |

### Console › APIs and services (`C-API`)

[Inventory](inventory.md#c4) · specs go in `web/e2e/tests/console/apis/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-API-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/apis/` | ⬜ |
| C-API-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/apis/` | ⬜ |
| C-API-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/apis/` | ⬜ |
| C-API-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/apis/` | ⬜ |
| C-API-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/apis/` | ⬜ |
| C-API-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/apis/` | ⬜ |
| C-API-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/apis/` | ⬜ |
| C-API-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/apis/` | ⬜ |
| C-API-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/apis/` | ⬜ |
| C-API-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/apis/` | ⬜ |
| C-API-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/apis/` | ⬜ |
| C-API-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/apis/` | ⬜ |

### Console › Permissions (`C-PRM`)

[Inventory](inventory.md#c5) · specs go in `web/e2e/tests/console/permissions/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-PRM-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/permissions/` | ⬜ |
| C-PRM-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/permissions/` | ⬜ |
| C-PRM-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/permissions/` | ⬜ |
| C-PRM-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/permissions/` | ⬜ |
| C-PRM-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/permissions/` | ⬜ |
| C-PRM-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/permissions/` | ⬜ |
| C-PRM-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/permissions/` | ⬜ |
| C-PRM-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/permissions/` | ⬜ |
| C-PRM-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/permissions/` | ⬜ |
| C-PRM-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/permissions/` | ⬜ |
| C-PRM-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/permissions/` | ⬜ |
| C-PRM-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/permissions/` | ⬜ |

### Console › Roles (`C-ROL`)

[Inventory](inventory.md#c6) · specs go in `web/e2e/tests/console/roles/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-ROL-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/roles/` | ⬜ |
| C-ROL-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/roles/` | ⬜ |
| C-ROL-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/roles/` | ⬜ |
| C-ROL-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/roles/` | ⬜ |
| C-ROL-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/roles/` | ⬜ |
| C-ROL-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/roles/` | ⬜ |
| C-ROL-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/roles/` | ⬜ |
| C-ROL-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/roles/` | ⬜ |
| C-ROL-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/roles/` | ⬜ |
| C-ROL-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/roles/` | ⬜ |
| C-ROL-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/roles/` | ⬜ |
| C-ROL-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/roles/` | ⬜ |
| C-ROL-13 | A | Add/remove permissions, assign users, attach policies | As inventory; access changes take effect on the next token | `tests/console/roles/` | ⬜ |

### Console › Policies (`C-POL`)

[Inventory](inventory.md#c7) · specs go in `web/e2e/tests/console/policies/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-POL-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/policies/` | ⬜ |
| C-POL-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/policies/` | ⬜ |
| C-POL-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/policies/` | ⬜ |
| C-POL-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/policies/` | ⬜ |
| C-POL-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/policies/` | ⬜ |
| C-POL-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/policies/` | ⬜ |
| C-POL-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/policies/` | ⬜ |
| C-POL-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/policies/` | ⬜ |
| C-POL-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/policies/` | ⬜ |
| C-POL-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/policies/` | ⬜ |
| C-POL-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/policies/` | ⬜ |
| C-POL-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/policies/` | ⬜ |

### Console › Identity providers (`C-IDP`)

[Inventory](inventory.md#c9) · specs go in `web/e2e/tests/console/identity-providers/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-IDP-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/identity-providers/` | ⬜ |
| C-IDP-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/identity-providers/` | ⬜ |
| C-IDP-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/identity-providers/` | ⬜ |
| C-IDP-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/identity-providers/` | ⬜ |
| C-IDP-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/identity-providers/` | ⬜ |
| C-IDP-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/identity-providers/` | ⬜ |
| C-IDP-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/identity-providers/` | ⬜ |
| C-IDP-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/identity-providers/` | ⬜ |
| C-IDP-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/identity-providers/` | ⬜ |
| C-IDP-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/identity-providers/` | ⬜ |
| C-IDP-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/identity-providers/` | ⬜ |
| C-IDP-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/identity-providers/` | ⬜ |

### Console › Registration flows (`C-REG`)

[Inventory](inventory.md#c10) · specs go in `web/e2e/tests/console/registration-flows/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-REG-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/registration-flows/` | ⬜ |
| C-REG-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/registration-flows/` | ⬜ |
| C-REG-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/registration-flows/` | ⬜ |
| C-REG-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/registration-flows/` | ⬜ |
| C-REG-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/registration-flows/` | ⬜ |
| C-REG-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/registration-flows/` | ⬜ |
| C-REG-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/registration-flows/` | ⬜ |
| C-REG-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/registration-flows/` | ⬜ |
| C-REG-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/registration-flows/` | ⬜ |
| C-REG-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/registration-flows/` | ⬜ |
| C-REG-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/registration-flows/` | ⬜ |
| C-REG-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/registration-flows/` | ⬜ |

### Console › Invites (`C-INV`)

[Inventory](inventory.md#c11) · specs go in `web/e2e/tests/console/invites/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-INV-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/invites/` | ⬜ |
| C-INV-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/invites/` | ⬜ |
| C-INV-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/invites/` | ⬜ |
| C-INV-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/invites/` | ⬜ |
| C-INV-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/invites/` | ⬜ |
| C-INV-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/invites/` | ⬜ |
| C-INV-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/invites/` | ⬜ |
| C-INV-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/invites/` | ⬜ |
| C-INV-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/invites/` | ⬜ |
| C-INV-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/invites/` | ⬜ |
| C-INV-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/invites/` | ⬜ |
| C-INV-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/invites/` | ⬜ |
| C-INV-13 | A | Invite → accept in the identity app → user exists with the invited roles | As inventory | `tests/console/invites/` | ⬜ |

### Console › Branding (`C-BRD`)

[Inventory](inventory.md#c12) · specs go in `web/e2e/tests/console/branding/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-BRD-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/branding/` | ⬜ |
| C-BRD-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/branding/` | ⬜ |
| C-BRD-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/branding/` | ⬜ |
| C-BRD-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/branding/` | ⬜ |
| C-BRD-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/branding/` | ⬜ |
| C-BRD-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/branding/` | ⬜ |
| C-BRD-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/branding/` | ⬜ |
| C-BRD-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/branding/` | ⬜ |
| C-BRD-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/branding/` | ⬜ |
| C-BRD-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/branding/` | ⬜ |
| C-BRD-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/branding/` | ⬜ |
| C-BRD-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/branding/` | ⬜ |
| C-BRD-13 | A | Apply a theme; the hosted login shows it | Identity app renders the theme | `tests/console/branding/` | ⬜ |

### Console › Email and SMS templates (`C-TPL`)

[Inventory](inventory.md#c13) · specs go in `web/e2e/tests/console/templates/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-TPL-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/templates/` | ⬜ |
| C-TPL-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/templates/` | ⬜ |
| C-TPL-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/templates/` | ⬜ |
| C-TPL-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/templates/` | ⬜ |
| C-TPL-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/templates/` | ⬜ |
| C-TPL-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/templates/` | ⬜ |
| C-TPL-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/templates/` | ⬜ |
| C-TPL-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/templates/` | ⬜ |
| C-TPL-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/templates/` | ⬜ |
| C-TPL-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/templates/` | ⬜ |
| C-TPL-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/templates/` | ⬜ |
| C-TPL-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/templates/` | ⬜ |

### Console › Security settings (`C-SEC`)

[Inventory](inventory.md#c14) · specs go in `web/e2e/tests/console/security/` · status: not written yet. Existing coverage: step-up.spec.ts (a session-settings save asks for step-up).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-SEC-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/security/` | ⬜ |
| C-SEC-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/security/` | ⬜ |
| C-SEC-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/security/` | ⬜ |
| C-SEC-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/security/` | ⬜ |
| C-SEC-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/security/` | ⬜ |
| C-SEC-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/security/` | ⬜ |
| C-SEC-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/security/` | ⬜ |
| C-SEC-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/security/` | ⬜ |
| C-SEC-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/security/` | ⬜ |
| C-SEC-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/security/` | ⬜ |
| C-SEC-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/security/` | ⬜ |
| C-SEC-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/security/` | ⬜ |
| C-SEC-13 | A | Each configure page (MFA, password, session, token, lockout, registration, threat) changes behaviour in the identity app | Policy enforced on the next sign-in | `tests/console/security/` | ⬜ |

### Console › Webhooks (`C-WHK`)

[Inventory](inventory.md#c15) · specs go in `web/e2e/tests/console/webhooks/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-WHK-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/webhooks/` | ⬜ |
| C-WHK-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/webhooks/` | ⬜ |
| C-WHK-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/webhooks/` | ⬜ |
| C-WHK-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/webhooks/` | ⬜ |
| C-WHK-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/webhooks/` | ⬜ |
| C-WHK-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/webhooks/` | ⬜ |
| C-WHK-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/webhooks/` | ⬜ |
| C-WHK-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/webhooks/` | ⬜ |
| C-WHK-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/webhooks/` | ⬜ |
| C-WHK-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/webhooks/` | ⬜ |
| C-WHK-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/webhooks/` | ⬜ |
| C-WHK-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/webhooks/` | ⬜ |

### Console › Events and event routes (`C-EVT`)

[Inventory](inventory.md#c16) · specs go in `web/e2e/tests/console/events/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-EVT-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/events/` | ⬜ |
| C-EVT-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/events/` | ⬜ |
| C-EVT-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/events/` | ⬜ |
| C-EVT-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/events/` | ⬜ |
| C-EVT-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/events/` | ⬜ |
| C-EVT-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/events/` | ⬜ |
| C-EVT-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/events/` | ⬜ |
| C-EVT-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/events/` | ⬜ |
| C-EVT-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/events/` | ⬜ |
| C-EVT-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/events/` | ⬜ |
| C-EVT-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/events/` | ⬜ |
| C-EVT-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/events/` | ⬜ |

### Console › Audit logs (`C-AUD`)

[Inventory](inventory.md#c17) · specs go in `web/e2e/tests/console/audit-logs/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-AUD-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/audit-logs/` | ⬜ |
| C-AUD-02 | B | — | — | — | ➖ read-only area |
| C-AUD-03 | C | — | — | — | ➖ read-only area |
| C-AUD-04 | D | — | — | — | ➖ read-only area (search/filter length only, covered in A) |
| C-AUD-05 | E | — | — | — | ➖ read-only area |
| C-AUD-06 | F | — | — | — | ➖ no writes |
| C-AUD-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/audit-logs/` | ⬜ |
| C-AUD-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/audit-logs/` | ⬜ |
| C-AUD-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/audit-logs/` | ⬜ |
| C-AUD-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/audit-logs/` | ⬜ |
| C-AUD-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/audit-logs/` | ⬜ |
| C-AUD-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/audit-logs/` | ⬜ |
| C-AUD-13 | A | Every Users write of this plan appears with actor, action and before/after | One record per write | `tests/console/audit-logs/` | ⬜ |

### Console › Monitoring and auth-event logs (`C-MON`)

[Inventory](inventory.md#c18) · specs go in `web/e2e/tests/console/monitoring/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-MON-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/monitoring/` | ⬜ |
| C-MON-02 | B | — | — | — | ➖ read-only area |
| C-MON-03 | C | — | — | — | ➖ read-only area |
| C-MON-04 | D | — | — | — | ➖ read-only area (search/filter length only, covered in A) |
| C-MON-05 | E | — | — | — | ➖ read-only area |
| C-MON-06 | F | — | — | — | ➖ no writes |
| C-MON-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/monitoring/` | ⬜ |
| C-MON-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/monitoring/` | ⬜ |
| C-MON-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/monitoring/` | ⬜ |
| C-MON-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/monitoring/` | ⬜ |
| C-MON-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/monitoring/` | ⬜ |
| C-MON-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/monitoring/` | ⬜ |

### Console › Dashboard (`C-DSH`)

[Inventory](inventory.md#c19) · specs go in `web/e2e/tests/console/dashboard/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-DSH-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/dashboard/` | ⬜ |
| C-DSH-02 | B | — | — | — | ➖ read-only area |
| C-DSH-03 | C | — | — | — | ➖ read-only area |
| C-DSH-04 | D | — | — | — | ➖ read-only area (search/filter length only, covered in A) |
| C-DSH-05 | E | — | — | — | ➖ read-only area |
| C-DSH-06 | F | — | — | — | ➖ no writes |
| C-DSH-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/dashboard/` | ⬜ |
| C-DSH-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/dashboard/` | ⬜ |
| C-DSH-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/dashboard/` | ⬜ |
| C-DSH-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/dashboard/` | ⬜ |
| C-DSH-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/dashboard/` | ⬜ |
| C-DSH-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/dashboard/` | ⬜ |

### Console › Workload identity (`C-WLI`)

[Inventory](inventory.md#c20) · specs go in `web/e2e/tests/console/workload-identity/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-WLI-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/workload-identity/` | ⬜ |
| C-WLI-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/workload-identity/` | ⬜ |
| C-WLI-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/workload-identity/` | ⬜ |
| C-WLI-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/workload-identity/` | ⬜ |
| C-WLI-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/workload-identity/` | ⬜ |
| C-WLI-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/workload-identity/` | ⬜ |
| C-WLI-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/workload-identity/` | ⬜ |
| C-WLI-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/workload-identity/` | ⬜ |
| C-WLI-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/workload-identity/` | ⬜ |
| C-WLI-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/workload-identity/` | ⬜ |
| C-WLI-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/workload-identity/` | ⬜ |
| C-WLI-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/workload-identity/` | ⬜ |

### Console › Messaging providers (`C-MSG`)

[Inventory](inventory.md#c21) · specs go in `web/e2e/tests/console/messaging/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-MSG-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/messaging/` | ⬜ |
| C-MSG-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/messaging/` | ⬜ |
| C-MSG-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/messaging/` | ⬜ |
| C-MSG-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/messaging/` | ⬜ |
| C-MSG-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/messaging/` | ⬜ |
| C-MSG-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/messaging/` | ⬜ |
| C-MSG-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/messaging/` | ⬜ |
| C-MSG-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/messaging/` | ⬜ |
| C-MSG-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/messaging/` | ⬜ |
| C-MSG-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/messaging/` | ⬜ |
| C-MSG-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/messaging/` | ⬜ |
| C-MSG-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/messaging/` | ⬜ |

### Console › Tenant settings (`C-TNS`)

[Inventory](inventory.md#c22) · specs go in `web/e2e/tests/console/tenant-settings/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-TNS-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-03 | C | Each format rule of each form | Field error per rule; no request | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-06 | F | Double click every submit and confirm button | Exactly one write | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/console/tenant-settings/` | ⬜ |
| C-TNS-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/console/tenant-settings/` | ⬜ |

### Identity › Sign-in flows (`I-LGN`)

[Inventory](inventory.md#c23) · specs go in `web/e2e/tests/identity/login/` · status: not written yet. Existing coverage: account.spec.ts, sms.spec.ts, social-mfa.spec.ts, protocol.spec.ts (password, TOTP, SMS, social with MFA, recovery code, return_to).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-LGN-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/identity/login/` | ⬜ |
| I-LGN-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/identity/login/` | ⬜ |
| I-LGN-03 | C | Each format rule of each form | Field error per rule; no request | `tests/identity/login/` | ⬜ |
| I-LGN-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/identity/login/` | ⬜ |
| I-LGN-05 | E | — | — | — | ➖ no unique fields |
| I-LGN-06 | F | Double click every submit and confirm button | Exactly one write | `tests/identity/login/` | ⬜ |
| I-LGN-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/identity/login/` | ⬜ |
| I-LGN-08 | H | — | — | — | ➖ anonymous flow; lockout and rate limits are rows I-LGN-13/14 |
| I-LGN-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/identity/login/` | ⬜ |
| I-LGN-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/identity/login/` | ⬜ |
| I-LGN-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/identity/login/` | ⬜ |
| I-LGN-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/identity/login/` | ⬜ |
| I-LGN-13 | A | Lockout after the configured failures; unlock by admin (C-USR) and by time | Locked page; unlocked | `tests/identity/login/` | ⬜ |
| I-LGN-14 | G | Rate limit on credential routes (10/min per IP) | Too-many-requests page, not a raw error | `tests/identity/login/` | ⬜ |

### Identity › Registration (`I-SGN`)

[Inventory](inventory.md#c24) · specs go in `web/e2e/tests/identity/register/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-SGN-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/identity/register/` | ⬜ |
| I-SGN-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/identity/register/` | ⬜ |
| I-SGN-03 | C | Each format rule of each form | Field error per rule; no request | `tests/identity/register/` | ⬜ |
| I-SGN-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/identity/register/` | ⬜ |
| I-SGN-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/identity/register/` | ⬜ |
| I-SGN-06 | F | Double click every submit and confirm button | Exactly one write | `tests/identity/register/` | ⬜ |
| I-SGN-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/identity/register/` | ⬜ |
| I-SGN-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/identity/register/` | ⬜ |
| I-SGN-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/identity/register/` | ⬜ |
| I-SGN-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/identity/register/` | ⬜ |
| I-SGN-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/identity/register/` | ⬜ |
| I-SGN-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/identity/register/` | ⬜ |

### Identity › Password reset (`I-PWR`)

[Inventory](inventory.md#c25) · specs go in `web/e2e/tests/identity/password-reset/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-PWR-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/identity/password-reset/` | ⬜ |
| I-PWR-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/identity/password-reset/` | ⬜ |
| I-PWR-03 | C | Each format rule of each form | Field error per rule; no request | `tests/identity/password-reset/` | ⬜ |
| I-PWR-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/identity/password-reset/` | ⬜ |
| I-PWR-05 | E | — | — | — | ➖ no unique fields |
| I-PWR-06 | F | Double click every submit and confirm button | Exactly one write | `tests/identity/password-reset/` | ⬜ |
| I-PWR-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/identity/password-reset/` | ⬜ |
| I-PWR-08 | H | — | — | — | ➖ anonymous flow |
| I-PWR-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/identity/password-reset/` | ⬜ |
| I-PWR-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/identity/password-reset/` | ⬜ |
| I-PWR-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/identity/password-reset/` | ⬜ |
| I-PWR-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/identity/password-reset/` | ⬜ |

### Identity › Sessions (`I-SES`)

[Inventory](inventory.md#c26) · specs go in `web/e2e/tests/identity/sessions/` · status: not written yet. Existing coverage: session.spec.ts (console logout ends the session).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-SES-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/identity/sessions/` | ⬜ |
| I-SES-02 | B | — | — | — | ➖ no form |
| I-SES-03 | C | — | — | — | ➖ no form |
| I-SES-04 | D | — | — | — | ➖ no form |
| I-SES-05 | E | — | — | — | ➖ no unique fields |
| I-SES-06 | F | Double click every submit and confirm button | Exactly one write | `tests/identity/sessions/` | ⬜ |
| I-SES-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/identity/sessions/` | ⬜ |
| I-SES-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/identity/sessions/` | ⬜ |
| I-SES-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/identity/sessions/` | ⬜ |
| I-SES-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/identity/sessions/` | ⬜ |
| I-SES-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/identity/sessions/` | ⬜ |
| I-SES-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/identity/sessions/` | ⬜ |

### Identity › MFA (`I-MFA`)

[Inventory](inventory.md#c27) · specs go in `web/e2e/tests/identity/mfa/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-MFA-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/identity/mfa/` | ⬜ |
| I-MFA-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/identity/mfa/` | ⬜ |
| I-MFA-03 | C | Each format rule of each form | Field error per rule; no request | `tests/identity/mfa/` | ⬜ |
| I-MFA-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/identity/mfa/` | ⬜ |
| I-MFA-05 | E | — | — | — | ➖ one enrolment per method |
| I-MFA-06 | F | Double click every submit and confirm button | Exactly one write | `tests/identity/mfa/` | ⬜ |
| I-MFA-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/identity/mfa/` | ⬜ |
| I-MFA-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/identity/mfa/` | ⬜ |
| I-MFA-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/identity/mfa/` | ⬜ |
| I-MFA-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/identity/mfa/` | ⬜ |
| I-MFA-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/identity/mfa/` | ⬜ |
| I-MFA-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/identity/mfa/` | ⬜ |

### Identity › Account and profile (`I-ACC`)

[Inventory](inventory.md#c28) · specs go in `web/e2e/tests/identity/account/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-ACC-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/identity/account/` | ⬜ |
| I-ACC-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/identity/account/` | ⬜ |
| I-ACC-03 | C | Each format rule of each form | Field error per rule; no request | `tests/identity/account/` | ⬜ |
| I-ACC-04 | D | min-1, min, max, max+1, unicode, whitespace-only for every bounded field | Client and server agree; accepted values saved | `tests/identity/account/` | ⬜ |
| I-ACC-05 | E | Duplicate of each unique field (name, slug, URI, key) | 409 on the field; case and tenant scope as designed | `tests/identity/account/` | ⬜ |
| I-ACC-06 | F | Double click every submit and confirm button | Exactly one write | `tests/identity/account/` | ⬜ |
| I-ACC-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/identity/account/` | ⬜ |
| I-ACC-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/identity/account/` | ⬜ |
| I-ACC-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/identity/account/` | ⬜ |
| I-ACC-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/identity/account/` | ⬜ |
| I-ACC-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/identity/account/` | ⬜ |
| I-ACC-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/identity/account/` | ⬜ |

### Identity › Consent and grants (`I-CON`)

[Inventory](inventory.md#c29) · specs go in `web/e2e/tests/identity/consent/` · status: not written yet. Existing coverage: protocol.spec.ts (consent screen).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-CON-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/identity/consent/` | ⬜ |
| I-CON-02 | B | — | — | — | ➖ no required fields |
| I-CON-03 | C | — | — | — | ➖ no format rules |
| I-CON-04 | D | — | — | — | ➖ no bounded fields |
| I-CON-05 | E | — | — | — | ➖ no unique fields |
| I-CON-06 | F | Double click every submit and confirm button | Exactly one write | `tests/identity/consent/` | ⬜ |
| I-CON-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/identity/consent/` | ⬜ |
| I-CON-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/identity/consent/` | ⬜ |
| I-CON-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/identity/consent/` | ⬜ |
| I-CON-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/identity/consent/` | ⬜ |
| I-CON-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/identity/consent/` | ⬜ |
| I-CON-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/identity/consent/` | ⬜ |

### Identity › Logout (`I-OUT`)

[Inventory](inventory.md#c30) · specs go in `web/e2e/tests/identity/logout/` · status: not written yet. Existing coverage: protocol.spec.ts (RP-initiated logout with and without post_logout_redirect_uri).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-OUT-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/identity/logout/` | ⬜ |
| I-OUT-02 | B | — | — | — | ➖ no form |
| I-OUT-03 | C | — | — | — | ➖ no form |
| I-OUT-04 | D | — | — | — | ➖ no form |
| I-OUT-05 | E | — | — | — | ➖ no unique fields |
| I-OUT-06 | F | Double click every submit and confirm button | Exactly one write | `tests/identity/logout/` | ⬜ |
| I-OUT-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/identity/logout/` | ⬜ |
| I-OUT-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/identity/logout/` | ⬜ |
| I-OUT-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/identity/logout/` | ⬜ |
| I-OUT-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/identity/logout/` | ⬜ |
| I-OUT-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/identity/logout/` | ⬜ |
| I-OUT-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/identity/logout/` | ⬜ |

### Identity › Account deletion (`I-DEL`)

[Inventory](inventory.md#c31) · specs go in `web/e2e/tests/identity/account-deletion/` · status: not written yet.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-DEL-01 | A | Create, edit, change status and delete with valid values; every action of the inventory section | Saved; UI confirms; API matches; side effects hold | `tests/identity/account-deletion/` | ⬜ |
| I-DEL-02 | B | Submit each form with every required field empty | Field errors and summary; no request | `tests/identity/account-deletion/` | ⬜ |
| I-DEL-03 | C | — | — | — | ➖ no format rules |
| I-DEL-04 | D | — | — | — | ➖ no bounded fields |
| I-DEL-05 | E | — | — | — | ➖ no unique fields |
| I-DEL-06 | F | Double click every submit and confirm button | Exactly one write | `tests/identity/account-deletion/` | ⬜ |
| I-DEL-07 | G | Stub a 500 on each write; trigger one real 4xx | Message shown; values kept; no success claimed | `tests/identity/account-deletion/` | ⬜ |
| I-DEL-08 | H | A role without the area's write permissions (`operator.role([...read])`) | Controls hidden; route refused; 403 from the browser | `tests/identity/account-deletion/` | ⬜ |
| I-DEL-09 | I | `otherTenant` resource ids on every route and write | 404; absent from lists | `tests/identity/account-deletion/` | ⬜ |
| I-DEL-10 | J | Reload and Back on dirty forms and mid-dialog; reload with filters/tabs | Prompt when dirty; nothing written; state kept | `tests/identity/account-deletion/` | ⬜ |
| I-DEL-11 | K | Each flow keyboard-only; axe on every page state and dialog | Completes; focus kept; no violations | `tests/identity/account-deletion/` | ⬜ |
| I-DEL-12 | L | Raw-key scan on every page, dialog, toast and error state | No raw keys | `tests/identity/account-deletion/` | ⬜ |

### Protocol › Public OAuth/OIDC endpoints (`P-OAU`)

[Inventory §32](inventory.md#c32) · specs go in `web/e2e/tests/identity/protocol/` (browser legs) and the Go e2e tier for pure API contracts · each endpoint is tested for: the success shape, every documented error (`error`/`error_description`, never the generic envelope), `Cache-Control: no-store` where required, client authentication methods, DPoP where supported, and replay (codes, refresh tokens, `jti`). Existing coverage: protocol.spec.ts (authorize + PKCE S256, `prompt=login`, `max_age`, `acr_values`, consent, logout), state-tamper.spec.ts, social-mfa.spec.ts.

| Case | Endpoint | Status |
|---|---|---|
| P-OAU-01 | Discovery (`/.well-known/openid-configuration`, OAuth AS metadata) | ⬜ |
| P-OAU-02 | JWKS | ⬜ |
| P-OAU-03 | Authorize (code + PKCE S256 only; `prompt`, `max_age`, `acr_values`, `request`/`request_uri` refused) | ⬜ |
| P-OAU-04 | PAR | ⬜ |
| P-OAU-05 | Token: authorization_code | ⬜ |
| P-OAU-06 | Token: refresh_token (rotation, reuse detection) | ⬜ |
| P-OAU-07 | Token: client_credentials | ⬜ |
| P-OAU-08 | Token: device_code + device_authorization | ⬜ |
| P-OAU-09 | Token: token-exchange | ⬜ |
| P-OAU-10 | Token: CIBA | ⬜ |
| P-OAU-11 | UserInfo (GET and POST) | ⬜ |
| P-OAU-12 | Introspection | ⬜ |
| P-OAU-13 | Revocation | ⬜ |
| P-OAU-14 | End session (GET and POST), back-channel logout | ⬜ |
