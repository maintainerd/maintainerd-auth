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

Status today: **console Users** is the reference area, written to the full taxonomy and run on 2026-12-06 ([report](reports/2026-12-06/summary.md)). **Console Roles** and **console Clients** follow it, run on 2026-12-19 ([report](reports/2026-12-19/summary.md)). **Identity Sign-in flows, Registration, Password reset and Logout** (`I-LGN`, `I-SGN`, `I-PWR`, `I-OUT`) were run on 2026-12-23 ([report](reports/2026-12-23-e/summary.md)); their tables list one row per case and the ➖ rows say what could not run. **Email and SMS templates, Messaging providers, Security settings and Webhooks** (`C-TPL`, `C-MSG`, `C-SEC`, `C-WHK`) were run on 2026-12-23 ([report](reports/2026-12-23-c/summary.md)); their tables list one row per case and the ➖ rows say what could not run. Every other area has its checklist below at the taxonomy level, with ⬜ until its lane writes the cases; the lane expands each row into one case per form or action of its [inventory](inventory.md) section, as Users does.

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
| C-USR-16 | K, L | axe and raw-key scan on the empty form and with every error shown | No violations; no raw keys | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
| C-USR-17 | A | Create with a phone typed in the national format | Stored as E.164 (`+1…`) | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ❌ [UIX-212](../planning/backlog/14-frontend/UIX-212-console-phone-field-stores-display-format-not-e164.md) |
| C-USR-18 | C | Type `Department` as a metadata key | Key becomes `department`; saved under that key | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ❌ [UIX-213](../planning/backlog/14-frontend/UIX-213-metadata-key-input-drops-capital-letters.md) |
| C-USR-19 | K | Open Status with Enter, ArrowDown, Enter | Value changes; focus stays on Status; Tab moves to Password | [create.spec.ts](../../web/e2e/tests/console/users/create.spec.ts) | ✅ |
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
| C-USR-33 | A, L | Details ⋮ → Activate on a suspended user | Dialog uses the suspended-user copy | [status.spec.ts](../../web/e2e/tests/console/users/status.spec.ts) | ✅ |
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
| C-USR-46 | H | Signed-in admin opens their own details menu | Delete User is disabled with an explanatory tooltip; no DELETE sent; account and session kept | [delete.spec.ts](../../web/e2e/tests/console/users/delete.spec.ts) | ✅ |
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
| C-USR-58 | K, L | axe and raw-key scan on the Roles tab and the dialog | No violations; no raw keys | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-59 | J | Tick a role, Cancel | No POST | [roles.spec.ts](../../web/e2e/tests/console/users/roles.spec.ts) | ✅ |
| C-USR-60 | A | Search by username, email, national phone; then a miss | One row each; empty state; no raw keys | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-61 | A, J | Filter Status = suspended; reload | Only suspended users; filter kept after reload | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-62 | J | Open a row, browser Back | Same filtered list URL and row | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-63 | L | A suspended user in the list and on the details page | Status shown as catalog copy ("Suspended") | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-64 | K, L | axe and raw-key scan on /users, the row menu and all nine details tabs | No violations; no raw keys | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-65 | K | Tab from search to New User, Enter | Opens /users/create | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-70 | H | Sign in as a `user:read`-only admin; open /users, /users/create, /users/:id/edit | List visible, no New User; create and edit show "You don't have access" | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-71 | H | Same admin opens a row menu | Only View Details offered | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-72 | H | Same admin's browser sends create, update, status, delete, assign | Every write 403; nothing changes | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-73 | H | Same admin assigns super-admin to themselves | 403; not assigned | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-75 | K | axe scan of the top bar | No violations | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-76 | I | Open another tenant's user: details, edit, search | "User not found"; not in search | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-77 | I | Browser sends GET/PUT/PATCH/POST roles/DELETE for another tenant's user | All 404; that user unchanged | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |
| C-USR-78 | I, E | Create a user with another tenant's username | 201: uniqueness is per tenant | [access.spec.ts](../../web/e2e/tests/console/users/access.spec.ts) | ✅ |

### Console › Setup (`C-SET`)

[Inventory](inventory.md#c1) · specs in [`web/e2e/tests/console/setup/`](../../web/e2e/tests/console/setup/) · 47 cases: 45 ✅, 2 ❌ on 2 tickets (run 2026-12-23, [report](reports/2026-12-23-a/summary.md)).

Scope: the wizard's two forms, the server's setup rules and refusals, and the sign-in shell pages. The shared stack is already set up by `global-setup.ts` when a spec starts, so the wizard pages are driven against a stubbed `GET /setup/status` and every write they send is checked on the wire or answered by a stub (C-SET-01…30); the server's own rules are checked with crafted requests, which a set-up instance still validates before it refuses them (C-SET-40…50); the pages around sign-in are in C-SET-60…72. Existing coverage: `global-setup.ts` (setup through the API), `session.spec.ts` and `state-tamper.spec.ts` (sign-in, sign-out, a tampered callback state). The first-run wizard end to end on an empty database could not be run in the shared stack (C-SET-92); done by hand it found UIX-259.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-SET-01 | A | Happy path | The token, name and display name are sent as entered (token in X-Setup-Token); the wizard moves on to the admin step | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-02 | B | Required fields empty | One message per field, aria-invalid, no request | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-03 | B, C | A whitespace-only setup token counts as empty; the tenant name pattern refuses capitals, underscores and spaces | As described | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-04 | D | The tenant name's own limits | 1 character refused, 2 to 100 accepted by the form | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-05 | D | The form refuses what the server refuses | A tenant name under 3 characters, with a leading or trailing hyphen, over 63 characters or reserved | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ❌ [UIX-260](../planning/backlog/14-frontend/UIX-260-setup-form-rules-differ-from-the-servers.md) |
| C-SET-06 | F | Double click on Create tenant | Exactly one POST | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-07 | G, L | A 500 on create_tenant (stubbed) | Error toast, the fields keep their values, the button is usable again, no success toast | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-08 | G, H | A real 4xx from the server | A wrong setup token is refused 401 and its message is shown; the form stays | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-09 | A | A status that says the tenant exists sends the visitor on to the sign-in page; an instance with no setup token asks for none | As described | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-10 | G, L | The status failing shows "Setup status unavailable" with Try again (never a blank page); Try again loads the form | As described | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-11 | J | Reload on the half-filled form starts it over with nothing sent; the token typed on this step is not kept in the URL | As described | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-12 | K | Keyboard only | Tab through the token, name and display name; Enter submits | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-13 | K, L | Axe scan and raw-key check | The empty form and with every error shown | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-20 | A | Happy path | Create_admin then complete are sent, in that order, and the wizard reloads to the sign-in page | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-21 | A | The admin's username, as the console derives it, is one the server accepts | As described | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ❌ [UIX-259](../planning/backlog/14-frontend/UIX-259-first-run-wizard-admin-step-always-fails.md) |
| C-SET-22 | B | Required fields empty | One message per field, aria-invalid, no request | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-23 | C | Formats | A malformed email, a password without upper/lower/digit/symbol, mismatched confirmation; no request | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-24 | D | The form's own limits | Password 7 refused, 8 accepted (with the allowed symbols), 128 accepted, 129 refused; email 255 accepted, 256 refused | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-25 | A | The token field is shown only when the instance asks for one; typed on the tenant step it is reused here | As described | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-26 | F | Double click on Complete setup | Exactly one create_admin and one complete | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-27 | G, L | A 500 on create_admin (stubbed) | Error toast, no complete sent, the values stay, the button is usable again | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-28 | G | A real 4xx from the server | The admin step is refused ("Validation failed") and its message is shown; nothing is created | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-29 | K, L | Keyboard only | Tab to Complete setup and Enter; the axe scan and the raw-key check of the empty and the error states | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-30 | J | A status that says the admin exists, or that no tenant exists yet, sends the visitor away from the admin step | As described | [wizard.spec.ts](../../web/e2e/tests/console/setup/wizard.spec.ts) | ✅ |
| C-SET-40 | H | A valid request to every setup write is refused 409 "setup is complete and locked" and creates nothing | As described | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-41 | H | A missing or wrong setup token is refused 401 on every setup write, before any other check | As described | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-42 | H | The status is public and tells a visitor only where setup stands; it never repeats the token | As described | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-43 | H | The wizard's pages in the browser | A set-up instance sends the visitor to the sign-in page and shows no form | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-44 | C, D | Create_tenant | Names under 3 or over 63 characters, capitals, underscores, hyphen edges, spaces, unicode and reserved names are refused 400 | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-45 | D | Create_tenant | Display names of 1 and 101 characters and a description over 200 are refused 400 | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-46 | D | Create_tenant | Values on the allowed side of every limit pass validation and meet the lock (409, not 400) | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-47 | C, D | Create_admin | A username with "@", under 3 or over 50 characters, or with spaces, a malformed or over-long email, and weak or over-long passwords are refused 400 | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-48 | D | Create_admin | Values on the allowed side of every limit pass validation and meet the lock (409, not 400) | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-49 | B | Register-control-service | A missing name or display name is refused 400 | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-50 | C | Setup writes are POST-only JSON | Other methods and a non-JSON body are refused, nothing changes | [server.spec.ts](../../web/e2e/tests/console/setup/server.spec.ts) | ✅ |
| C-SET-60 | A, K, L | The sign-in page names the console and its one action; Sign in starts an authorization-code request with PKCE and a state | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-61 | A | "/" and "/login" are the same page and never redirect on their own | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-62 | G, L | The callback shows a short message for each authorization error; the server's description is plain text, never HTML | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-63 | G | A callback with a code but an unknown state, and one with nothing, say the link expired or sign-in did not complete; Try again restarts sign-in | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-64 | A, K, L | /logout with no sign-out failure recorded goes to the sign-in page; with one recorded it says so and offers Try again and Continue to sign in | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-65 | A, K, L | /no-access and /service-unavailable are static dead ends with an action | Sign in, and Try again | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-66 | H | An address behind the sign-in with no session sends the visitor to the hosted sign-in, never to a blank page | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-67 | G, L | The bootstrap failing (GET /tenant answers 500, stubbed) shows "Service unavailable", not a blank page; Try again recovers | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-68 | K | Keyboard only | Tab reaches Sign in and Enter starts the sign-in | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-70 | A, K, L | An unknown address shows "Page not found" inside the console shell; Back to dashboard returns | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-71 | A | /no-access for a signed-in user offers Back to your dashboard | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-72 | H | The wizard's pages for a signed-in admin do not show a form either | As described | [shell.spec.ts](../../web/e2e/tests/console/setup/shell.spec.ts) | ✅ |
| C-SET-90 | E | — | — | — | ➖ the wizard creates the first tenant and admin, so nothing exists to duplicate (the server's lock is C-SET-40); tenant-name uniqueness is C-TEN-09 |
| C-SET-91 | I | — | — | — | ➖ a single tenant exists at setup |
| C-SET-92 | A, H | First-run wizard end to end on an empty database, through the UI with `SETUP_BOOTSTRAP_TOKEN` | Lands signed-in on the dashboard; the setup endpoints then refuse | — | ⬜ not run: `global-setup.ts` completes first-run before any spec, so the wizard is driven against a stubbed status (C-SET-01…30) and the server rules with crafted requests (C-SET-40…50); the end-to-end run needs a Playwright project with its own empty database. Run by hand on 2026-12-23 it found [UIX-259](../planning/backlog/14-frontend/UIX-259-first-run-wizard-admin-step-always-fails.md) |

### Console › Tenants (`C-TEN`)

[Inventory](inventory.md#c2) · specs in [`web/e2e/tests/console/tenants/`](../../web/e2e/tests/console/tenants/) · 99 cases: 84 ✅, 15 ❌ on 12 tickets (run 2026-12-23, [report](reports/2026-12-23-a/summary.md)).

Scope: create, edit, status changes and delete of a tenant; the Members tab (add, change role, invite, transfer ownership, remove); the listing and details pages; and the access rules around them. Existing coverage: `suspended-tenant.spec.ts` (a suspended tenant cannot be signed in to). Notes for readers of the cases: a tenant is always created pending and becomes active when its first owner is added (MTN-018); adding a pool user as a member gives the tenant its own copy of the account, so member rows are matched by email; the stack has no email provider, so a real invitation cannot be sent (C-TEN-84) and the invite dialog is exercised with the send stubbed; no user can sign in to a regular tenant on this stack (C-TEN-143).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-TEN-01 | A | Happy path | Name, display name and description saved as entered; the new tenant is listed | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-02 | A | The Status chosen on the create form is the status the tenant gets | As described | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ❌ [UIX-263](../planning/backlog/14-frontend/UIX-263-tenant-create-status-select-is-ignored.md) |
| C-TEN-03 | B | Required fields empty | One error per field, summary, aria-invalid, no request | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-04 | C | The name field only lets slug characters in, lowercased; the pattern and reserved rules refuse the rest | As described | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-05 | D | Boundaries | Name 2/3/63/64, unicode and whitespace-only; display name 255/256; description 7/8/200/201 | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-06 | D | Boundaries saved by the server | 3 and 63 character names, 255 character display name, 8 and 200 character descriptions | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-07 | D | The server enforces the same limits as the form (crafted requests) | As described | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-08 | D | A display name past the 255 column is refused by the server, not stored cut or answered 500 | As described | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ❌ [TEN-029](../planning/backlog/04-tenancy-clients-setup/TEN-029-tenant-display-name-over-255-answers-500.md) |
| C-TEN-09 | E | Duplicate name | Refused on the field, one POST answers 409, nothing created | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-10 | C, E | A reserved name typed past the form is refused by the server on the Name field | As described | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-11 | E | A name released by a deleted tenant stays reserved for it | Refused on the Name field | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-12 | F | Double click on Create Tenant | Exactly one POST, one tenant | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-13 | G, L | POST answers 500 (stubbed) | Error toast, the form keeps its values and is usable again | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-14 | J | Reload with a half-filled form prompts first; the reloaded form is empty and nothing was created | As described | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-15 | J | Cancel with edits asks first | Keep editing keeps them, Discard changes leaves; a clean form leaves without asking | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-16 | J | After a successful create, browser Back sends no POST and leaves one tenant | As described | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-17 | K | Keyboard only | Tab through name, display name, description and status; Enter creates the tenant | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-18 | K, L | Axe scan and raw-key check | The empty form, every error shown, the discard dialog | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ✅ |
| C-TEN-19 | D | A 200 character description of multi-byte characters is saved | As described | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-TEN-20 | A | Happy path | Display name and description saved; the name and status are unchanged | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-21 | A | Renaming moves the tenant | The toast names the new console URL and the API holds the new name | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-22 | B | Edit with the required fields cleared | Errors, summary, no PUT | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-23 | C, D | Edit | Name of 2 and 64 characters, a reserved name, a 256 character display name, a 201 character description | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-24 | E | Renaming to another tenant's name | One PUT answers 409, the error is on the Name field, nothing renamed | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-25 | F | Double click on Update Tenant | Exactly one PUT | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-26 | G, L | PUT answers 500 (stubbed) | Error toast, the edit stays in the form, nothing saved | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-27 | G, L | An unknown id and a malformed id show "Tenant not found", with no raw keys | As described | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-28 | H | The system tenant | Name disabled, Update Tenant disabled, a warning says why; the API refuses to rename it | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-29 | J | Back with an unsaved edit asks first; Keep editing keeps it; a saved form leaves without asking; reload shows the saved value | As described | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-30 | J | Reload with an unsaved edit prompts first; nothing is written | As described | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-31 | K | Keyboard only | Tab to the display name, replace it, Enter saves | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-32 | K, L | Axe scan and raw-key check | The edit form, with errors, the discard dialog and the not-found state | [edit.spec.ts](../../web/e2e/tests/console/tenants/edit.spec.ts) | ✅ |
| C-TEN-40 | A | The row menu offers only the transitions valid for the status (pending, active, inactive, suspended) | As described | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-41 | A | Deactivate from the row | The dialog explains the effect; toast, the row says Inactive, the API agrees | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-42 | A | Suspend from the details header (sign-in of a suspended tenant is covered by suspended-tenant.spec.ts); after a reload the badge says Suspended and Activate is offered | As described | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-43 | A | Activate a pending tenant from the row | As described | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-44 | F | Double click on the status confirm | Exactly one PUT | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-45 | J | Cancel and Escape on the status confirm send nothing and leave the status | As described | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-46 | G, L | PUT /status answers 500 (stubbed) | Error toast, no success claimed, the status stays | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-47 | A | Delete from the row | The button waits for the exact name; toast, gone from the list and the API | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-48 | A | Delete from the details header lands on /tenants | As described | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-49 | F | Double click on Delete | Exactly one DELETE | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-50 | J | Cancel with the name typed sends no DELETE; the tenant stays | As described | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-51 | G | DELETE answers 500 (stubbed) | Error toast, the tenant stays listed | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-52 | D | The server checks confirm_name | A wrong or missing name is refused (crafted requests), the tenant stays | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-53 | C | The status endpoint refuses a value outside the four statuses (crafted request) | As described | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-54 | H | The root (system) tenant has no status actions and no Delete, in the row or the header; the API refuses both | As described | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-55 | K | Keyboard only | Row menu, Suspend Tenant, confirm with the keyboard | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-56 | K | Keyboard only | Type the name, Tab to Delete, Enter | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-57 | K, L | Axe scan and raw-key check | The row menu, the status dialog, the delete dialog and the toast | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ✅ |
| C-TEN-58 | A | After a status change the details header shows the new status and offers the transitions of the new status | As described | [status.spec.ts](../../web/e2e/tests/console/tenants/status.spec.ts) | ❌ [UIX-265](../planning/backlog/14-frontend/UIX-265-tenant-details-header-keeps-old-status.md) |
| C-TEN-60 | A | Add a member | Search, tick, Add Member; toast, listed with the Member badge, the API has the row | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-61 | A | Adding the first member as Owner (root IT) makes a pending tenant active | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-62 | E | A user who is already a member is not offered again in Add Member | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ❌ [UIX-268](../planning/backlog/14-frontend/UIX-268-add-member-keeps-offering-existing-members.md) |
| C-TEN-63 | A | Add Member sends exactly one POST and adds one member | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-64 | G, L | POST members answers 500 (stubbed) | Error toast, the dialog stays with the user ticked, nothing added | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-65 | J | Cancel and Escape on Add Member write nothing; reopening shows no leftover selection | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-66 | A | Change a member's role | Save role waits for a change; toast "Role updated", the badge and the API agree | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-67 | G | PATCH role answers 500 (stubbed) | Error toast, no success, the role stays | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-68 | C | The role endpoint refuses a role outside owner/admin/member, and a second owner (crafted requests) | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-69 | A, B | Invite a member (the send is stubbed, the stack has no email provider) | Send invitation waits for a valid email; toast names the address; one POST | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-70 | D | Invite server rules | An email over 255 characters, a malformed email and an unknown role are refused (crafted requests) | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-71 | G, L | POST invites answers 500 (stubbed) | Error toast, the dialog keeps the address, no success | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-72 | A, B | Transfer ownership (root IT reassigning) | Transfer needs a new owner and a reason; roles swap, the API agrees | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-73 | G | PATCH role answers 500 on a transfer (stubbed) | Error toast, the owner stays | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-74 | B | With no other active member the transfer dialog says so and offers nothing to pick | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-75 | A | Remove a member | Type their username; toast, gone from the list and the API; the owner has no Remove | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-76 | G, J | Cancel on Remove sends no DELETE; DELETE answering 500 (stubbed) shows an error and keeps the member | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-77 | A | A removed member's account in the tenant is deactivated | They are no longer listed as an active member | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-78 | A, J | The members search filters by name, email and username; a miss shows "No members found"; the tab survives a reload | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-79 | I | A tenant's members cannot be reached through another tenant's URL (crafted requests answer 404) | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-80 | K | Keyboard only | Enter opens Add Member, Space ticks the user, Enter on Add Member | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-81 | K, L | Axe scan and raw-key check | The members tab and the add, invite, role, transfer and remove dialogs | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-82 | K | Closing a dialog by Escape returns focus to the control that opened it | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-83 | A | The Add Member search narrows the list of users to what was typed | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ❌ [UIX-266](../planning/backlog/14-frontend/UIX-266-add-member-search-is-never-sent.md) |
| C-TEN-84 | G | Inviting a member while no email delivery is configured is answered with a message the admin can act on, not a bare 500 | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ❌ [TEN-030](../planning/backlog/04-tenancy-clients-setup/TEN-030-tenant-member-invite-answers-500-without-email-delivery.md) |
| C-TEN-85 | F | Double click on Add Member in the dialog | Exactly one POST | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ❌ [UIX-267](../planning/backlog/14-frontend/UIX-267-tenant-member-dialogs-accept-a-second-click.md) |
| C-TEN-86 | F | Double click on Save role | Exactly one PATCH | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ❌ [UIX-267](../planning/backlog/14-frontend/UIX-267-tenant-member-dialogs-accept-a-second-click.md) |
| C-TEN-87 | F | Double click on Send invitation | Exactly one POST | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ❌ [UIX-267](../planning/backlog/14-frontend/UIX-267-tenant-member-dialogs-accept-a-second-click.md) |
| C-TEN-88 | F | Double click on Transfer Ownership | Exactly one PATCH | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ❌ [UIX-267](../planning/backlog/14-frontend/UIX-267-tenant-member-dialogs-accept-a-second-click.md) |
| C-TEN-89 | E | Adding a user who is already a member is refused by the API with 409; nothing is duplicated | As described | [members.spec.ts](../../web/e2e/tests/console/tenants/members.spec.ts) | ✅ |
| C-TEN-90 | D | A display name or a description of nothing but spaces is refused on the field; no request | As described | [create.spec.ts](../../web/e2e/tests/console/tenants/create.spec.ts) | ❌ [UIX-261](../planning/backlog/14-frontend/UIX-261-tenant-form-accepts-whitespace-only-text.md) |
| C-TEN-100 | A | Search finds a tenant by name; a miss shows the empty state with no raw keys | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-101 | A | Search finds a tenant by display name alone | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ❌ [UIX-262](../planning/backlog/14-frontend/UIX-262-tenants-search-requires-the-term-in-name-and-display-name.md) |
| C-TEN-102 | A, J | The status filter offers every status a tenant can have, narrows the list and survives a reload | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-103 | A | The status filter can select Pending, the status every new tenant starts in | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ❌ [UIX-264](../planning/backlog/14-frontend/UIX-264-tenants-status-filter-has-no-pending.md) |
| C-TEN-104 | J | A row opens the details page; browser Back returns to the same filtered list | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-105 | A | The details page shows the tenant, its console and login URLs and the Members tab | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-106 | K, L | Axe scan and raw-key check | The listing, the details page and the Members tab | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-107 | K | Keyboard only | Tab reaches search, then New Tenant; Enter opens /tenants/create | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-108 | J | Reload on the Members tab keeps the tab | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-120 | H | A tenant:read-only admin sees the list but not New Tenant; /tenants/create and /tenants/:id/edit are refused | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-121 | H | A tenant:read-only admin is not offered Edit, status, Delete, Add Member, Invite or a member menu | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ❌ [UIX-269](../planning/backlog/14-frontend/UIX-269-tenant-and-settings-pages-offer-actions-the-role-cannot-perform.md) |
| C-TEN-122 | H | Writes from a tenant:read-only session are refused by the server (403), nothing changes | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-123 | H | A user with no tenant permission cannot read tenants | The route is refused and the API answers 403 | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-124 | H | A lesser admin cannot make themselves a tenant owner or grant themselves a role | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-140 | I | Another tenant's members and an unknown tenant answer 404 on every member route (crafted requests) | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-141 | I | A tenant's users are not in the root tenant's user list or search | As described | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-142 | E, I | Tenant names are global | A second tenant cannot take another tenant's name, in any case | [access.spec.ts](../../web/e2e/tests/console/tenants/access.spec.ts) | ✅ |
| C-TEN-143 | H, I | A regular tenant's console has no Tenants area (root only), and its admin cannot read or write another tenant's resources | Route refused; 403 or 404 from that browser | — | ⬜ not run: no user can sign in to a regular tenant on this stack. Root IT cannot give a tenant user a verified email or a role it does not hold itself, and email delivery is not configured, so the tenant's console cannot be reached with a session. Isolation is covered from the root side in C-TEN-79, C-TEN-140 to C-TEN-142 |

### Console › Clients (`C-CLI`)

[Inventory](inventory.md#c3) · specs in [`web/e2e/tests/console/clients/`](../../web/e2e/tests/console/clients/) · 138 cases: 119 ✅, 19 ❌ on 14 tickets (run 2026-12-19).

Scope: create (each client type), edit, status, delete, secret rotation, redirect URIs, logout URLs and web origins, identity providers, APIs and permissions, roles, the listing and its filters. The tabs read-only for a lesser role are scanned in C-CLI-178. Not covered: federation token exchange against a live upstream (needs an external IdP), DCR-registered clients (no DCR flow here), mTLS client authentication (refused by the server, UIX-228), and a cross-tenant provider connection (the root tenant has no admin route to another tenant's providers).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-CLI-01 | A | Happy path, traditional web app | Saved as entered; the secret is shown once and never again | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-02 | A | Happy path, single page app | No secret, public client, URIs and web origins saved | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-03 | A | Happy path, native mobile app | A reverse-domain custom scheme redirect is accepted | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-04 | A | Happy path, machine to machine | Scopes saved, the shown secret mints a token, a wrong one does not | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-05 | B | Required fields empty | Inline errors, summary, no request | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-06 | C | Invalid formats | A domain that is not a host, a short display name; no request | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-07 | C | Type each invalid redirect URI (http, fragment, `javascript:`, credentials, custom scheme on an SPA, bad scheme on mobile, relative path) and submit | Each is refused with its reason (relative path: by the browser); loopback http accepted; no POST | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-08 | C | Refresh lifetime below access; private_key_jwt without keys; invalid JWKS JSON; a JWK with a private member | Each refused with its reason; no POST | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-09 | C | Open the Token Endpoint Auth Method select of a traditional client | No TLS Client Auth or Self-Signed TLS Client Auth (the server refuses them) | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ❌ [UIX-228](../planning/backlog/14-frontend/UIX-228-client-form-offers-mtls-auth-methods-the-server-refuses.md) |
| C-CLI-10 | D | Boundaries | Name 2/3/50/51, display name 7/8/200/201, domain 2/3/253/254; unicode and whitespace-only | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-11 | D | Display name of eight spaces | Refused with the required message; no POST | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ❌ [TEN-028](../planning/backlog/04-tenancy-clients-setup/TEN-028-client-display-name-accepts-only-spaces.md) |
| C-CLI-12 | C | The name field keeps the letters typed | Capitals are lower-cased, not dropped; other symbols are dropped | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ❌ [UIX-223](../planning/backlog/14-frontend/UIX-223-slug-inputs-drop-capital-letters.md) |
| C-CLI-13 | D | Boundaries saved by the server | 3 and 50 character names, 8 and 200 character display names, 253 character domain | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-14 | D | Crafted POSTs: name 2/51, display name 7/201, bad type/status, domain 2/254/bad host, no config, 17 KB config, grant/auth mismatches | Every one answers 400 | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-15 | D | Crafted POSTs with names `Has Space!`, `UPPER-CASE`, `dots.and/slashes` | Refused (400), as the form refuses them | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ❌ [TEN-027](../planning/backlog/04-tenancy-clients-setup/TEN-027-client-name-rules-are-not-enforced-by-the-server.md) |
| C-CLI-16 | E | Duplicate name | Refused on the field, nothing created | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-CLI-17 | E | Duplicates | The server answers 409 for a retyped name; display names may repeat | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-18 | F | Double submit | One POST, one client | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-19 | G, L | Server error on create | The message is shown, the form keeps its values | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-20 | G | The client is created but its URIs fail to save | The user is told, and is not left to create a second client | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-21 | G | The secret survives a failed URI save | A confidential client shows its credentials with the reason | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-22 | J | Refresh mid-form | The browser asks first, nothing is created | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-23 | J | Back mid-form | "Discard changes?" keeps or drops the edit; back after create sends no second POST | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-24 | K | Keyboard only | Fill the basics and submit without a pointer | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-25 | K | Keyboard only | Choosing a client type keeps focus on the field | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ❌ [UIX-235](../planning/backlog/14-frontend/UIX-235-client-type-select-loses-focus-after-a-keyboard-choice.md) |
| C-CLI-26 | K, L | Axe scan and raw-key check | The form for each client type, then with errors shown | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-27 | K, L | Axe scan and raw-key check | The credentials panel shown after creating a confidential client | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ✅ |
| C-CLI-135 | E | A name differing only by case is the same client | The server refuses it | [create.spec.ts](../../web/e2e/tests/console/clients/create.spec.ts) | ❌ [TEN-027](../planning/backlog/04-tenancy-clients-setup/TEN-027-client-name-rules-are-not-enforced-by-the-server.md) |
| C-CLI-30 | A | Happy path | Change the display name, status, domain, URIs and metadata; the rest is kept | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-31 | A | Edit an m2m client (name, scopes) and save | The secret from creation still gets a token | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-32 | A | Edit a client with two redirect URIs, remove one, Update | Saved with one URI | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-33 | B, D | Required and boundary rules on edit | Empty name and display name, 51-character name; no PUT | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-34 | E | Renaming onto another client's name | 409 on the field, client unchanged; its own name is no duplicate | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-CLI-35 | E | Edit a client and save it under its own name | No duplicate error; saved | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-36 | E | A client changed by someone else after the form loaded is not overwritten | The save answers 409 | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-37 | F | Double click Update Client | One PUT | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-38 | G | Server error on update | Shown, the edit stays in the form, nothing claims success | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-39 | G | Server error while saving the URIs of an edit | Shown, nothing claims success | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-40 | G, L | Open /clients/<unknown uuid>/edit, /clients/not-a-uuid and the details routes | "Client not found" state, no crash, no raw keys | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-41 | A | Open the edit form of `auth-console`; PUT a change | Fields and Update disabled, system warning; the server refuses | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-42 | J | Edit, Cancel → Keep editing, Update, reload the edit page, Cancel | Prompt only while dirty; the saved value is shown after the reload | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-43 | J | Refresh with an unsaved edit | The browser asks first and nothing is written | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-44 | K | Keyboard only | Tab to Display Name, replace, Enter on Update Client | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-45 | K, L | Axe scan and raw-key check | The edit form of each client type and the discard dialog | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ✅ |
| C-CLI-46 | K | Edit a client with two redirect URIs; axe and the remove button | The trash button has an accessible name | [edit.spec.ts](../../web/e2e/tests/console/clients/edit.spec.ts) | ❌ [UIX-229](../planning/backlog/14-frontend/UIX-229-uri-row-remove-button-has-no-accessible-name.md) |
| C-CLI-50 | A | Deactivate from the row | The dialog explains the effect; toast, badge, saved; the client can no longer sign in | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-51 | A | Activate from the row | Toast, saved, the client works again | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-52 | A | Open the row menu of an active, an inactive and the built-in console client | Only the valid items (the system client: View Details and Edit Client) | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-53 | A | The server refuses what the menu hides | A system client cannot be deactivated or deleted | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-54 | A | Details ⋮ → Deactivate Client, then Activate Client | Toasts; API inactive then active | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-55 | A, L | List an inactive client | Status shown as catalog copy ("Inactive") | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-56 | A | Delete from the row | The button waits for the exact name; toast, gone from the list, the API and the token endpoint | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-57 | A | Details ⋮ → Delete Client; type the name; Delete | Toast; lands on /clients; API 404 | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-58 | E | Delete a client, create another with its name | 201: the name is free again | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-59 | F | Double click on the status confirm | One PUT | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-60 | F | Double click on Delete | One DELETE (row and header) | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-61 | J | Open the deactivate and the delete dialogs; Cancel, Escape | No PUT and no DELETE; the client is unchanged | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-62 | G | Server error on status and on delete | Shown, nothing claims success, the client stays | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-63 | K | Keyboard only | Row menu, Deactivate Client, confirm with the keyboard | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-64 | K | Keyboard only | Type the name, Tab to Delete, Enter | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-65 | K, L | Axe scan and raw-key check | Deactivate dialog, delete dialog and the toast | [status.spec.ts](../../web/e2e/tests/console/clients/status.spec.ts) | ✅ |
| C-CLI-80 | A | Credentials tab of an m2m client | Confidential model, client id and UUID, hashed-secret note, Rotate Secret; no secret shown | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-81 | A | Credentials tab of an SPA; POST rotate-secret | Public client, no Rotate Secret; the server refuses | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-82 | A | Rotate | The dialog warns, the new secret is shown once, the old one works for the grace period, the new one now | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-83 | A | Rotate, then Copy on the new secret | Toast; the clipboard holds the secret | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-84 | A | Copy the client id and the client UUID | The clipboard holds each; toast for the UUID | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-85 | A | Rotating again retires the earlier secrets | Only the newest and the one before it are accepted | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-86 | D | Grace period limits | 0 revokes the old secret at once; negative and more than 168 hours are refused | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-87 | J | Open the rotate dialog; Cancel, Escape | No POST; the secret still works | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-88 | G | Server error on rotate | Shown, no secret displayed, the old secret still works | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-89 | A | Credentials tab of `auth-console`; POST rotate-secret | No Rotate Secret; the server refuses | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-90 | K | Keyboard only | Open the dialog, confirm with Enter | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-91 | K, L | Axe scan and raw-key check | The tab, the rotate dialog and the revealed secret | [credentials.spec.ts](../../web/e2e/tests/console/clients/credentials.spec.ts) | ✅ |
| C-CLI-100 | A | Details › URIs & Origins of a client with all three kinds | Each URI under its heading; no raw keys | [uris.spec.ts](../../web/e2e/tests/console/clients/uris.spec.ts) | ✅ |
| C-CLI-101 | A | Details › URIs & Origins of an m2m client | Empty state | [uris.spec.ts](../../web/e2e/tests/console/clients/uris.spec.ts) | ✅ |
| C-CLI-102 | A | Replace semantics | A type that is sent is replaced, a type that is left out is untouched, an empty list clears it | [uris.spec.ts](../../web/e2e/tests/console/clients/uris.spec.ts) | ✅ |
| C-CLI-103 | A | One URI at a time | Add, change and delete through the URI endpoints; the same URI twice is refused | [uris.spec.ts](../../web/e2e/tests/console/clients/uris.spec.ts) | ✅ |
| C-CLI-104 | D | Length limits | 5 to 2048 characters each, at most 100 per type, no blank entries | [uris.spec.ts](../../web/e2e/tests/console/clients/uris.spec.ts) | ✅ |
| C-CLI-105 | C | PUT redirect URIs of an SPA and a mobile client: http, fragment, `javascript:`, `data:`, credentials, relative, custom scheme (SPA), bad scheme and `file:` (mobile); and the valid ones | The invalid are 400; https, loopback http and a reverse-domain scheme on mobile are 200 | [uris.spec.ts](../../web/e2e/tests/console/clients/uris.spec.ts) | ✅ |
| C-CLI-107 | I | Browser sends GET, PUT and POST URIs for another tenant's client | All 404; that client's URIs unchanged | [uris.spec.ts](../../web/e2e/tests/console/clients/uris.spec.ts) | ✅ |
| C-CLI-108 | K, L | Axe scan and raw-key check | The URIs tab with every kind of URI | [uris.spec.ts](../../web/e2e/tests/console/clients/uris.spec.ts) | ✅ |
| C-CLI-120 | A | Add an API with two permissions | Toast, listed with its permission count, saved | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-121 | A | Add an API without permissions | It is listed with the empty-permissions note | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-122 | B | No API chosen | Add API cannot be pressed and sends nothing | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-123 | E | An API already on the client | The server refuses it a second time (409) and the dialog says so | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-124 | F | Double click on Add API | One POST | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ❌ [UIX-226](../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-CLI-125 | G | Server error on add | Shown, nothing claims success, the dialog stays | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-126 | J | Open Add API, pick an API, Cancel | No POST | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-127 | A | Add a permission through the API's menu; remove one permission; remove the API (type its name) | Toasts; one DELETE each; the API and permissions themselves survive | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-128 | G | Server error on remove | Shown, the API stays listed | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-129 | D | POST: no permissions, a bad id, a permission under another API, the same permission twice, no APIs | 400, 400, 4xx, 409, 400 | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-130 | I | POST another tenant's API to this tenant's client | 400/404; not added | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-131 | K | Keyboard only | Open the dialog, pick the API with the keyboard, add | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-132 | K, L | Axe scan and raw-key check | The tab, the add dialog and the remove dialog | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ✅ |
| C-CLI-133 | A | Type an API's display name into the picker search | The option is listed | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ❌ [UIX-231](../planning/backlog/14-frontend/UIX-231-add-api-dialog-search-matches-the-uuid-not-the-name.md) |
| C-CLI-134 | D | Search `webhook-endpoint:read` (the 101st+ permission of the Auth API) in Add API | The permission is found | [apis.spec.ts](../../web/e2e/tests/console/clients/apis.spec.ts) | ❌ [UIX-225](../planning/backlog/14-frontend/UIX-225-assign-dialogs-list-only-the-first-100-rows.md) |
| C-CLI-140 | A | Assign a role | Toast, listed on the tab, saved | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ✅ |
| C-CLI-141 | B | Nothing ticked | Assign Roles is disabled or says so, and sends nothing; roles already held are not offered | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ✅ |
| C-CLI-142 | F | Double click on Assign Roles | One POST | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ❌ [UIX-226](../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-CLI-143 | G | Server error on assign | Shown, the dialog keeps the selection | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ✅ |
| C-CLI-144 | J | Tick a role, Cancel | No POST | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ✅ |
| C-CLI-145 | A | Remove a role from the client | Confirm, toast, gone; the role itself is kept | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ✅ |
| C-CLI-146 | G | Server error on remove | Shown, the role stays listed | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ✅ |
| C-CLI-147 | E | A role gives the client its permissions | The client can be granted a role, the role cannot be a duplicate | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ✅ |
| C-CLI-148 | I | POST another tenant's role to this tenant's client | 400/404; not assigned | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ✅ |
| C-CLI-149 | D | 100 roles sort before the target; search it in Assign Roles to Client | The 101st role is found and assigned | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ❌ [UIX-225](../planning/backlog/14-frontend/UIX-225-assign-dialogs-list-only-the-first-100-rows.md) |
| C-CLI-150 | K | Keyboard only | Open the dialog, search, tick, assign | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ✅ |
| C-CLI-151 | K, L | Axe scan and raw-key check | The Roles tab and the assign dialog | [roles.spec.ts](../../web/e2e/tests/console/clients/roles.spec.ts) | ❌ [UIX-234](../planning/backlog/14-frontend/UIX-234-role-users-and-client-roles-rows-nest-a-button-inside-a-button.md) |
| C-CLI-155 | K, L | Axe scan and raw-key check | The tab, the editor, the connect and disconnect dialogs | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ❌ [UIX-230](../planning/backlog/14-frontend/UIX-230-client-connection-editor-controls-have-no-accessible-name.md) |
| C-CLI-160 | A | Identity Providers tab of a new client | Built-in provider, Default, connection UUID, no raw keys | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ✅ |
| C-CLI-161 | A | The built-in connection cannot be disconnected | No menu item, and the server refuses | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ✅ |
| C-CLI-162 | A | Connect a provider | Toast, listed, saved; one POST on a double click | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ❌ [UIX-226](../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-CLI-163 | B | Nothing ticked | Connect sends nothing; a connected provider is not offered again | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ✅ |
| C-CLI-164 | A | Disconnect | The button waits for the provider's name; toast, gone; the provider itself is kept | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ✅ |
| C-CLI-165 | G | Server error on connect and on disconnect | Shown, nothing claims success, state unchanged | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ✅ |
| C-CLI-166 | J | Connect dialog → Cancel; Disconnect confirmation → Escape | No POST, no DELETE | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ✅ |
| C-CLI-167 | A | Edit Connection | Enabled, token exchange and display order are saved; Done closes the editor | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ✅ |
| C-CLI-168 | D | The connection rules the server holds | A provider twice, a negative display order, an unknown provider, an empty id | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ✅ |
| C-CLI-169 | K | Keyboard only | Open Connect provider, tick, connect | [providers.spec.ts](../../web/e2e/tests/console/clients/providers.spec.ts) | ✅ |
| C-CLI-170 | A | Search by name and by display name; then a miss | One row each; empty state; no raw keys | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-171 | A, J | Filter Status = inactive; reload | Only inactive clients; filter kept after the reload | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-172 | A | Filter Client Type = m2m | Only m2m clients, shown as "Machine to Machine" | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-173 | A | Search the built-in console client; filter Type = system | System badge on the built-in; regular clients drop out | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-174 | J | Open a row, browser Back | Same filtered list URL and row | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-175 | A | Details and the OAuth & Tokens tab of a traditional client | UUID, type, domain, grants and auth method as saved; no raw keys | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-176 | L | Details › Metadata | Renders under catalog headings; no raw keys | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-177 | J | Open `?tab=credentials`, reload | The Credentials tab stays selected | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-178 | K, L | Axe scan and raw-key check | The listing, the row menu and every details tab | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-179 | K | Keyboard only | Tab reaches search, then New Client; Enter opens /clients/create | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-180 | H | Sign in as a `client:read` admin; open /clients, /clients/create, /clients/:id/edit | List visible, no New Client; create and edit show "You don't have access" | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-181 | H | Same admin opens a row menu, the header and the four tabs | Only View Details; no Edit, ⋮, Rotate Secret, Add API, Assign Role, Connect provider | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ❌ [UIX-233](../planning/backlog/14-frontend/UIX-233-role-and-client-menus-offer-actions-the-role-cannot-perform.md) |
| C-CLI-182 | H | Same admin's browser sends create, update, status, delete, rotate, URIs, assign role | Every write 403; nothing changes | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-183 | H | A user holding only `user:read` opens /clients and GETs /clients | "You don't have access"; 403 | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-184 | H | A `client:read` admin POSTs rotate-secret | 403; the body carries no secret | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-190 | I | Another tenant's client is not found in this console | Details, edit, listing search | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-191 | I | Browser sends GET (client, config, URIs, APIs, roles, providers), PUT, status, rotate, URIs, DELETE for another tenant's client | All 404; that client unchanged | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-192 | I, E | Creating a client with the name another tenant uses succeeds | Uniqueness is per tenant | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ✅ |
| C-CLI-193 | A | Search the name of a client whose display name is worded differently | The client is found | [access.spec.ts](../../web/e2e/tests/console/clients/access.spec.ts) | ❌ [UIX-232](../planning/backlog/14-frontend/UIX-232-client-search-requires-the-term-in-name-and-display-name.md) |

### Console › Services (`C-SVC`)

[Inventory](inventory.md#c4) · specs in [`web/e2e/tests/console/services/`](../../web/e2e/tests/console/services/) · 82 cases: 70 ✅, 10 ❌, 2 ➖ (run 2026-12-19, [report](reports/2026-12-19-iam/summary.md)). Scope: list, form, status changes, delete, details, service policy assignment and removal.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-SVC-01 | A | New Service: every field (name, display name, description, version, status Maintenance) → Create Service | Toast "Service created successfully", back on /services; API returns every field as entered | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-02 | B | Submit the empty create form; then clear Version | Inline required errors on Service Name, Display Name, Version; summary "3 fields need attention"; `aria-invalid`; no POST | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-03 | C | Type `bad name!_ü` into Service Name | Input strips to `badname` as typed (no pattern error reachable); Display Name of 1 char shows its minimum error | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-04 | C | Type `Payments` into Service Name | Capitals are lowercased, not dropped | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ❌ [UIX-223](../planning/backlog/14-frontend/UIX-223-slug-inputs-drop-capital-letters.md) |
| C-SVC-05 | D | Name 2/3/50/51 and whitespace-only; display name 2/3/100/101; version 20/21; description 255/256 | Each limit shown with the rule's message; min/max accepted | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-06 | D | Create with 3- and 50-character names, 20-character version, 255-character description | All saved by the server | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-06b | D | Create with a 255-character description and a 100-character display name made of `é` | Saved (limits are characters, not bytes) | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-SVC-07 | C | POST /services with a name with spaces/capitals, then a blank version | 400 (the console rules hold on the server) | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ❌ [IAM-041](../planning/backlog/05-iam-pdp-grpc-federation/IAM-041-service-name-rules-not-enforced-by-server.md) |
| C-SVC-08 | E | Create with an existing name | One POST answers 409; error on Service Name; still on the form; one such service | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-SVC-09 | E | Create `QA-SVC-…` when `qa-svc-…` exists | Refused (names are case-insensitive) | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ❌ [IAM-041](../planning/backlog/05-iam-pdp-grpc-federation/IAM-041-service-name-rules-not-enforced-by-server.md) |
| C-SVC-09b | E, I | Create the same name in another tenant (admin route) | 201: uniqueness is per tenant | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-10 | F | Double click Create Service | Exactly one POST; one service | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-11 | G, L | POST answers 500 (stubbed) | Error toast; form keeps its values and is re-enabled; no raw keys | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-12 | G | Real 409 on create | Server's message shown; values kept; form enabled | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-13 | J | Fill half the form, reload | `beforeunload` prompt; empty form after; nothing created | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-14 | J | Cancel with edits → Keep editing, Discard; create, then browser Back | Prompt keeps or drops the edit; Back sends no write | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-15 | K | Tab Service Name → Display Name → Description → Version → Status; Enter submits | Focus order as listed; service created | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-16 | K, L | axe and raw-key scan on the empty form, with errors, and the discard dialog | No violations; no raw keys | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-20 | A | Details → Edit: change display name, description, version, status → Update Service | Toast; back on /services; API shows the edit | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-21 | B | Edit: clear name, display name, version | Required errors; no PUT | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-22 | C, D | Edit: 51-character name, 21-character version | Max errors; no PUT | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-23 | E | Edit: rename onto another service's name | 409 on Service Name; service unchanged | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-SVC-24 | F | Double click Update Service | Exactly one PUT | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-25 | G | PUT answers 500 (stubbed) | Error toast; edit stays in the form; service unchanged | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-26 | G, L | Open /services/<unknown uuid> and /services/not-a-uuid (details and edit) | "Service not found" state, no crash, no raw keys | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-27 | J | Back with an unsaved edit → Keep editing; save; reload; Cancel | Prompt only while dirty; reload shows the saved value | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-28 | K | Keyboard: Tab to Display Name, replace, Enter | Saved | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-29 | K, L | axe and raw-key scan on the edit form | No violations; no raw keys | [form.spec.ts](../../web/e2e/tests/console/services/form.spec.ts) | ✅ |
| C-SVC-30 | A | Row ⋯: Set Maintenance → Deprecate → Deactivate → Activate, each confirmed | Toast "Service status updated to …", badge follows, API matches | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-31 | A | Row and header menus for a maintenance service | Every status except the current one is offered | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-32 | A | Details ⋮ → Deactivate Service, then Activate Service | Toasts; API inactive then active | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-33 | A, L | Open Deactivate Service from the row | Dialog explains that APIs and policies will no longer be available | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-34 | F | Double click the Deprecate confirm | Exactly one PUT | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-35 | J | Cancel, then Escape, on the confirm dialog | No PUT; status unchanged | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-36 | G | PUT status answers 500 (stubbed) | Error toast; no success toast; badge still active | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-37 | K | Keyboard: row menu → Deprecate Service → confirm with Enter | Deprecated | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-38 | K, L | axe and raw-key scan on the confirm dialog and the toast | No violations; no raw keys | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-39 | H | Open a system service: row menu, details header, and the API (PUT, status, DELETE) | Only View Details offered; no Edit/actions; the server answers 400 and nothing changes | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-40 | C | PUT status with `suspended` and with no status | 400; status unchanged | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-50 | A | Details ⋮ → Delete Service; wrong name, then the right name; Delete | Button disabled until the name matches; toast; /services; API 404 | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-51 | A | Delete from the row | Toast; gone from the listing and the API | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-52 | F | Double click Delete | Exactly one DELETE | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-53 | J | Type the name, Cancel | No DELETE; service still there | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-54 | G | DELETE answers 500 (stubbed) | Error toast; still on the details page; service kept | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-55 | A | Delete a service that has a policy assigned | Service deleted; the policy still exists | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-56 | K | Keyboard: type the name, Tab to Delete, Enter | Deleted | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-57 | K, L | axe and raw-key scan on the delete dialog | No violations; no raw keys | [status.spec.ts](../../web/e2e/tests/console/services/status.spec.ts) | ✅ |
| C-SVC-60 | A | Details › Policies → Add Policy → search → tick → Assign Policies | "1 policy assigned successfully"; listed on the tab; API has it | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-61 | B | Open the dialog with nothing ticked; search an assigned policy; search a miss | Assign disabled; assigned policies not offered; "No policies found matching your search" | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-62 | A | Select all on three searched policies; untick; tick again; Assign | "3 policies selected" / "3 policies assigned successfully"; API has all three | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-63 | E | POST the same service policy twice through the API | Idempotent: one assignment | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-64 | F | Double click Assign Policies | Exactly one POST per policy | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ❌ [UIX-226](../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-SVC-65 | G | POST answers 500 (stubbed) | Error toast; dialog stays with the selection; nothing assigned | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-66 | G | The policy is deleted while the dialog is open, then Assign | The refusal is shown; dialog stays; nothing assigned | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-67 | J | Tick a policy, Cancel; reload on the Policies tab | No POST; tab kept after reload | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-68 | K | Keyboard: open dialog, type search, Space on the checkbox, Enter on Assign | Assigned | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-69 | K, L | axe and raw-key scan on the empty Policies tab and the assign dialog | No violations; no raw keys | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-69b | K | axe scan on the Policies tab with an assigned policy | No violations (a row is a button that holds a menu button) | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ❌ [UIX-234](../planning/backlog/14-frontend/UIX-234-role-users-and-client-roles-rows-nest-a-button-inside-a-button.md) |
| C-SVC-70 | A | Row ⋯ → Remove from Service → Remove | Toast `Policy "…" removed successfully`; gone from the tab; API drops it; the policy itself survives | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-71 | F | Double click Remove | Exactly one DELETE | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-72 | J | Cancel, then Escape, on the remove dialog | No DELETE; policy still assigned | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-73 | G | DELETE answers 500 (stubbed) | Error toast; no success claimed; policy still listed | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-75 | K | Keyboard: row menu → Remove from Service → Enter | Removed | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-76 | K, L | axe and raw-key scan on the row menu and the remove dialog | No violations; no raw keys | [policies.spec.ts](../../web/e2e/tests/console/services/policies.spec.ts) | ✅ |
| C-SVC-80 | A | Type a service's name into the listing search | One row | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ❌ [UIX-237](../planning/backlog/14-frontend/UIX-237-multi-field-listing-search-requires-every-field-to-match.md) |
| C-SVC-80b | A, L | Search a seeded service by name; then a miss | One row; empty state; no raw keys | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-81 | A, J | Filter Status = maintenance; reload | Only that status; filter kept after reload | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-82 | J | Open a row, browser Back | Same filtered list URL and row | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-83 | L | Details header of a deprecated service; the system service row | Status and type as catalog copy; System marked | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-84 | A | APIs tab of a service without, then with, an API | Empty state; the API is listed | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-85 | K, L | axe and raw-key scan on /services, the row menu, both details tabs and the header menu | No violations; no raw keys | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-86 | K | Tab from search to New Service, Enter | Opens /services/create | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-87 | J | Open the Policies tab; reload | Tab is in the URL and survives the reload | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-90 | H | Sign in as a `service:read`-only admin; open /services, /services/create, /services/:id/edit | List visible, no New Service; create and edit show "You don't have access" | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-91 | H | Same admin opens the row menu, the details header and the Policies tab | Only View Details offered; no Edit, status, Delete, Add Policy or Remove | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ❌ [UIX-233](../planning/backlog/14-frontend/UIX-233-role-and-client-menus-offer-actions-the-role-cannot-perform.md) |
| C-SVC-92 | H | Same admin's browser sends create, update, status, assign and delete | Every write 403; nothing changes | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-93 | H | A `service:policy:assign`-only admin sends a removal | 403; the assignment stays | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-95 | I | Open another tenant's service: details, edit, search | "Service not found"; not in search | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-96 | I | Browser sends GET/PUT/status/POST policy/DELETE policy/DELETE for another tenant's service | All 404; that service unchanged | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-97 | I | Assign another tenant's policy to this tenant's service; search it in the dialog | 404; not offered | [access.spec.ts](../../web/e2e/tests/console/services/access.spec.ts) | ✅ |
| C-SVC-74 | H | Remove a policy from a system service through the API | 403 | — | ➖ no system service holds a policy and a human cannot detach one again, so the case cannot clean up after itself |
| C-SVC-98 | D | Assign dialog with more than 100 policies ("Showing the first … of …") | Cap hint shown; search reaches the rest | `tests/console/services/` | ➖ would need 101 seeded policies per run; covered by `PolicyAssignDialog.test.tsx` |

### Console › APIs (`C-API`)

[Inventory](inventory.md#c4) · specs in [`web/e2e/tests/console/apis/`](../../web/e2e/tests/console/apis/) · 90 cases: 75 ✅, 15 ❌, 0 ➖ (run 2026-12-19, [report](reports/2026-12-19-iam/summary.md)). Scope: list, form, status, delete, details and the API permission management (Add, Edit, Delete Permission).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-API-01 | A | Happy path | Every field, saved as entered, no access-token switch on create | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-02 | A | An empty Identifier is generated by the server (urn) | An empty Identifier is generated by the server (urn) | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-03 | B | Required fields empty | Inline errors, summary, no request | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-04 | C | Invalid identifiers | Http, ftp, fragment, padded, bare urn, free text | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-05 | C | The API name field keeps lowercase letters, digits and hyphens | Correct behaviour asserted; fails on the ticket | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ❌ [UIX-223](../planning/backlog/14-frontend/UIX-223-slug-inputs-drop-capital-letters.md) |
| C-API-06 | D | Boundaries | Name 2/3/50/51, display name 2/3/50/51, description 200/201, identifier 255/256 | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-07 | D | Boundaries saved by the server | 3 and 50 character names and display names, 200 character description, 255 character identifier | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-08 | D | The server refuses what the client refuses | 51 characters, 201 characters, bad identifier | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-09 | C | The server enforces the slug rule on the API name (lowercase letters, digits, hyphens) | Correct behaviour asserted; fails on the ticket | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ❌ [IAM-036](../planning/backlog/05-iam-pdp-grpc-federation/IAM-036-api-name-rules-not-enforced-by-server.md) |
| C-API-10 | D | A display name of only spaces is refused | Correct behaviour asserted; fails on the ticket | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ❌ [TEN-028](../planning/backlog/04-tenancy-clients-setup/TEN-028-client-display-name-accepts-only-spaces.md) |
| C-API-11 | E | Duplicate name | Refused on the field, still one API | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-API-12 | E | Duplicate identifier | Refused on the Identifier field (identifiers are unique across tenants) | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-API-13 | F | Double submit | One POST, one API | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-14 | G, L | Server error | The message is shown, the form keeps its values | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-15 | J | Refresh mid-form | The browser asks first, nothing is created | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-16 | J | Cancel mid-form | "Discard changes?" keeps or drops the edit; Back after create sends nothing | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-17 | K | Keyboard only | Tab through the fields, pick the service and submit with Enter | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-18 | K, L | Axe scan and raw-key check | Empty form, every error, the service list | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-19 | A | An inactive API created in the console is listed as inactive and keeps its service | An inactive API created in the console is listed as inactive and keeps its service | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ✅ |
| C-API-20 | A | The chosen service stays named in the Service field after the list closes | Correct behaviour asserted; fails on the ticket | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ❌ [UIX-243](../planning/backlog/14-frontend/UIX-243-searchable-select-loses-the-selected-label.md) |
| C-API-21 | D | A 50 character display name and 200 character description of multi-byte letters pass the form and the server | Correct behaviour asserted; fails on the ticket | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-API-22 | J | Back after a successful create shows an empty create form | Correct behaviour asserted; fails on the ticket | [create.spec.ts](../../web/e2e/tests/console/apis/create.spec.ts) | ❌ [UIX-239](../planning/backlog/14-frontend/UIX-239-policy-form-keeps-submitted-values-after-back.md) |
| C-API-30 | A | Happy path from the details header | Edit fields, service, status and the token switch; saved as entered | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-31 | A | The Identifier is read-only on edit and is not changed by an edit | The Identifier is read-only on edit and is not changed by an edit | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-32 | A | The server ignores an identifier sent on update | The server ignores an identifier sent on update | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-33 | B | Required fields cleared | Inline errors, summary, no request | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-34 | C, D | Boundaries on edit | Name 2 and 51, display name 51, description 201 | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-35 | E | Renaming to a name another API holds is refused on the field; the API is unchanged | Correct behaviour asserted; fails on the ticket | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-API-36 | F | Double click Update API | One PUT | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-37 | G | Server error on update | Error toast, the edit stays in the form | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-38 | G, L | Unknown and malformed ids show "API not found", no raw keys | Unknown and malformed ids show "API not found", no raw keys | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-39 | J | Back with an unsaved edit asks first; Keep editing keeps it; after saving, Cancel leaves without a prompt; reload keeps the saved value | Back with an unsaved edit asks first; Keep editing keeps it; after saving, Cancel leaves without a prompt; reload keeps the saved value | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-40 | K | Keyboard only | Tab to Display Name, replace, Enter saves | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-41 | K, L | Axe scan and raw-key check | The edit form, with errors, and the discard dialog | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-42 | H | A system API | Form is read-only, no Edit on its header, no actions in its row menu | [edit.spec.ts](../../web/e2e/tests/console/apis/edit.spec.ts) | ✅ |
| C-API-50 | A | Deactivate from the list row | Dialog, toast, badge, saved; then activate from the details header | [status.spec.ts](../../web/e2e/tests/console/apis/status.spec.ts) | ✅ |
| C-API-51 | A | Menus offer only the valid transition; a system API offers none | Menus offer only the valid transition; a system API offers none | [status.spec.ts](../../web/e2e/tests/console/apis/status.spec.ts) | ✅ |
| C-API-52 | F | Double click on the confirm | One PUT | [status.spec.ts](../../web/e2e/tests/console/apis/status.spec.ts) | ✅ |
| C-API-53 | J | Cancel and Escape send nothing and leave the status | Cancel and Escape send nothing and leave the status | [status.spec.ts](../../web/e2e/tests/console/apis/status.spec.ts) | ✅ |
| C-API-54 | G | Server error | Error toast, no success toast, the status is unchanged | [status.spec.ts](../../web/e2e/tests/console/apis/status.spec.ts) | ✅ |
| C-API-55 | K | Keyboard only | Row menu, Deactivate API, confirm with Enter | [status.spec.ts](../../web/e2e/tests/console/apis/status.spec.ts) | ✅ |
| C-API-56 | K, L | Axe scan and raw-key check | The status dialog and the toast | [status.spec.ts](../../web/e2e/tests/console/apis/status.spec.ts) | ✅ |
| C-API-57 | C | The server refuses an unknown status and a system API status change | The server refuses an unknown status and a system API status change | [status.spec.ts](../../web/e2e/tests/console/apis/status.spec.ts) | ✅ |
| C-API-60 | A | From the details page | Type-to-confirm (wrong name keeps Delete disabled), toast, list, 404; its permissions go with it | [delete.spec.ts](../../web/e2e/tests/console/apis/delete.spec.ts) | ✅ |
| C-API-61 | A | From the list row; the API is gone from the list | From the list row; the API is gone from the list | [delete.spec.ts](../../web/e2e/tests/console/apis/delete.spec.ts) | ✅ |
| C-API-62 | F | Double click on Delete | One DELETE | [delete.spec.ts](../../web/e2e/tests/console/apis/delete.spec.ts) | ✅ |
| C-API-63 | J | Cancel after typing the name sends nothing | Cancel after typing the name sends nothing | [delete.spec.ts](../../web/e2e/tests/console/apis/delete.spec.ts) | ✅ |
| C-API-64 | G | Server error | Error toast, still on the details page | [delete.spec.ts](../../web/e2e/tests/console/apis/delete.spec.ts) | ✅ |
| C-API-65 | K | Keyboard only | Type the name, Tab to Delete, Enter | [delete.spec.ts](../../web/e2e/tests/console/apis/delete.spec.ts) | ✅ |
| C-API-66 | K, L | Axe scan and raw-key check | The delete dialog | [delete.spec.ts](../../web/e2e/tests/console/apis/delete.spec.ts) | ✅ |
| C-API-67 | H | The server refuses to delete a system API | The server refuses to delete a system API | [delete.spec.ts](../../web/e2e/tests/console/apis/delete.spec.ts) | ✅ |
| C-API-70 | A | Add a permission | Saved as entered, listed on the tab, owned by the API | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-71 | A | Edit a permission | The dialog is pre-filled; name, description and status are saved | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-72 | A | Delete a permission | Type-to-confirm its name, toast, gone from the tab and the API | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-73 | B | Required fields empty | Inline errors, no request | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-74 | C | Invalid names | Capitals, no colon, empty segment, spaces, double separators | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-75 | C, G | A name the form accepts but the server refuses (5 segments, reserved namespace) is explained on the field | Correct behaviour asserted; fails on the ticket | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-API-76 | D | Boundaries | Name 2/3/50/51, description 200/201 | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-77 | D | Boundaries saved by the server | 3 and 50 character names, a 200 character description | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-78 | D | The server refuses names and descriptions beyond the limits and a system namespace | The server refuses names and descriptions beyond the limits and a system namespace | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-79 | B | The form requires a description, the server does not | The form requires a description, the server does not | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-80 | E | A name another permission of the same API holds is refused on the field, nothing is created | Correct behaviour asserted; fails on the ticket | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-API-81 | E, I | Permission names are unique per service | Refused in a sibling API, allowed in another service; renaming onto a sibling is refused | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-82 | F | Double click on Create Permission, Update Permission | One write each | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-83 | F | Double click on Update Permission | One PUT | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-84 | F | Double click on the delete confirm | One DELETE | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-85 | G | Server error on create, update and delete | Error toast, the dialog keeps its values, nothing claims success | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-86 | J | Cancel and Escape drop an edit and send nothing; the tab survives a reload | Cancel and Escape drop an edit and send nothing; the tab survives a reload | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-87 | K | Keyboard only | Open the dialog, fill it, Enter creates; Delete from the row menu | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-88 | K | After the Add Permission dialog closes, focus returns to the button that opened it | Correct behaviour asserted; fails on the ticket | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ❌ [UIX-236](../planning/backlog/14-frontend/UIX-236-dialog-close-drops-focus-to-body.md) |
| C-API-89 | K, L | Axe scan and raw-key check | The tab, the add and edit dialogs with errors, the delete dialog | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-90 | H | A system permission offers no Edit or Delete, and the server refuses both | A system permission offers no Edit or Delete, and the server refuses both | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ✅ |
| C-API-91 | J | Reopening Add Permission after Cancel starts with an empty form | Correct behaviour asserted; fails on the ticket | [permissions.spec.ts](../../web/e2e/tests/console/apis/permissions.spec.ts) | ❌ [UIX-238](../planning/backlog/14-frontend/UIX-238-permission-dialog-keeps-abandoned-values.md) |
| C-API-100 | A | Open the listing after seeding an API | The row shows the API, its service and an active badge | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-100b | A | Search by the API name alone, then by its display name alone | One row each | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ❌ [UIX-237](../planning/backlog/14-frontend/UIX-237-multi-field-listing-search-requires-every-field-to-match.md) |
| C-API-101 | A, L | A miss shows the empty state, with no raw keys | A miss shows the empty state, with no raw keys | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-102 | A, J | The Status and Type filters narrow the list and survive a reload | The Status and Type filters narrow the list and survive a reload | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-103 | A, J | A row opens the details page (header, type, Permissions tab); Back returns to the same filtered list | A row opens the details page (header, type, Permissions tab); Back returns to the same filtered list | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-104 | A | The details header of a system API says so | The details header of a system API says so | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-105 | K, L | Axe scan and raw-key check | The listing, its filter popover and row menu, and the details page | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-106 | K | Keyboard only | Tab from the search to New API, Enter opens /apis/create | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-110 | H | An api | Read-only admin sees the list, but /apis/create and /apis/:id/edit are refused | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-111 | H | An api | Read-only admin is not offered Edit, status, Delete, Add Permission or permission row actions | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ❌ [UIX-233](../planning/backlog/14-frontend/UIX-233-role-and-client-menus-offer-actions-the-role-cannot-perform.md) |
| C-API-112 | H | The lesser admin\ | The lesser admin\ | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-113 | H | A user with no api, service or policy read permission is refused the APIs area and its reads | A user with no api, service or policy read permission is refused the APIs area and its reads | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-114 | H | Write permissions without step-up are not the point | An api:create-only admin can create but not update or delete | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-120 | I | Another tenant\ | Another tenant\ | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-121 | I | The browser cannot read or change another tenant\ | The browser cannot read or change another tenant\ | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-122 | I, E | Uniqueness is per tenant for names and permission names, and global for identifiers | Uniqueness is per tenant for names and permission names, and global for identifiers | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |
| C-API-123 | I | The service picker of the create form never offers another tenant\ | The service picker of the create form never offers another tenant\ | [access.spec.ts](../../web/e2e/tests/console/apis/access.spec.ts) | ✅ |

### Console › Permissions (`C-PRM`)

[Inventory](inventory.md#c5) · specs in [`web/e2e/tests/console/permissions/`](../../web/e2e/tests/console/permissions/) · 37 cases: 29 ✅, 8 ❌, 0 ➖ (run 2026-12-19, [report](reports/2026-12-19-iam/summary.md)). Scope: the Permissions listing and the Add Permission dialog; edit, status and delete of a permission are made on the API details page (C-API) and covered here at the server contract.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-PRM-01 | A | New Permission: pick an API, name, description, Create Permission | Toast "Permission created successfully"; dialog closes; API returns the permission under that API as entered | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-02 | A | Create with status Inactive | Saved inactive | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-03 | B | Submit the empty dialog | "API is required", "Permission name is required", "Description is required"; `aria-invalid`; no POST | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-04 | C | Names `Users:read`, `users`, `users:`, `:read`, `users::read`, spaces, accents, `users.read:all`; then valid 2 to 4 segment names | Pattern message on each bad name; none on the good ones | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-05 | C | A five-segment name (form accepts, server allows 2 to 4) | Server's 400 shown on the Permission Name field | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-PRM-06 | C | Reserved namespace `tenant:delete` | 400 "reserved 'tenant:' namespace" shown on the Permission Name field; nothing minted | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-PRM-07 | D | Name of 2, 3, 50, 51 characters, whitespace-only, padded; description 200/201 (ASCII and accented), empty | Max/min/pattern messages; 3, 50 and 200 accepted | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-08 | D | Create with a 3- and a 50-character name and 200/199-character descriptions | Both saved by the server as entered | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-18 | D | Create with a 200-character description made of `é` | Saved (the limit is in characters) | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-PRM-09 | E | Create a name another API of the same service already holds | 409 shown on the Permission Name field; still one such permission | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-PRM-10 | E | Same name under an API of another service | Accepted: uniqueness is per service | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-11 | F | Double click Create Permission | Exactly one POST; one permission | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-12 | G, L | POST answers 500 (stubbed), then succeeds | Error toast; dialog keeps its values and is re-enabled; no success toast; no raw keys | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-13 | G, L | A real 400 (`role:create`, reserved) | Server's reason shown; dialog and values kept | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-14 | J | Cancel, Escape, reload with a filled dialog; create then Back/Forward | Nothing written; dialog reopens empty; no second POST | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-15 | K | Keyboard only: New Permission, API picker, name, description, Create (Enter) | Focus order as listed; created | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-16 | K, L | axe and raw-key scan on the empty dialog, the API picker (match and no match), the errors, the toast | No violations; no raw keys | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ✅ |
| C-PRM-17 | A | Pick an API outside the picker's first 20 | The chosen API stays shown in the picker | [create.spec.ts](../../web/e2e/tests/console/permissions/create.spec.ts) | ❌ [UIX-243](../planning/backlog/14-frontend/UIX-243-searchable-select-loses-the-selected-label.md) |
| C-PRM-20 | A | Search by the permission's name alone, by its description, a miss | One row each; empty state; no raw keys | [listing.spec.ts](../../web/e2e/tests/console/permissions/listing.spec.ts) | ❌ [UIX-237](../planning/backlog/14-frontend/UIX-237-multi-field-listing-search-requires-every-field-to-match.md) |
| C-PRM-21 | A, J | Filter Status = inactive, Type = system; reload | Only matching rows; filters kept after reload | [listing.spec.ts](../../web/e2e/tests/console/permissions/listing.spec.ts) | ✅ |
| C-PRM-22 | A | Columns of a custom and a system permission | Description, API display name, status badge; "System" only on system rows | [listing.spec.ts](../../web/e2e/tests/console/permissions/listing.spec.ts) | ✅ |
| C-PRM-23 | J | Click a row; open /permissions/:id | Stays on the list (no details page); the id route is "not found" | [listing.spec.ts](../../web/e2e/tests/console/permissions/listing.spec.ts) | ✅ |
| C-PRM-24 | K, L | axe and raw-key scan on the list, the filter menu and the empty state | No violations; no raw keys | [listing.spec.ts](../../web/e2e/tests/console/permissions/listing.spec.ts) | ✅ |
| C-PRM-25 | K | Tab from search to New Permission, Enter, Escape | Dialog opens and closes; focus returns to New Permission | [listing.spec.ts](../../web/e2e/tests/console/permissions/listing.spec.ts) | ❌ [UIX-236](../planning/backlog/14-frontend/UIX-236-dialog-close-drops-focus-to-body.md) |
| C-PRM-26 | J | Search, reload, open another page, Back | Search and list kept | [listing.spec.ts](../../web/e2e/tests/console/permissions/listing.spec.ts) | ✅ |
| C-PRM-30 | H | `permission:read`-only admin opens /permissions | List visible, New Permission not offered | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ❌ [UIX-233](../planning/backlog/14-frontend/UIX-233-role-and-client-menus-offer-actions-the-role-cannot-perform.md) |
| C-PRM-31 | H | Same admin's browser sends create, update, status, delete | Every write 403; nothing changes | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-32 | H, L | Admin without `permission:read` opens /permissions and GETs the API | "You don't have access"; 403 | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-33 | H | Admin with `permission:create` mints `tenant:delete`, `role:create`, … and assigns super-admin to self | 400 each; nothing minted; self-assignment 403 | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-34 | H, C | Rename a permission to a reserved, 5-segment, upper-case, 1-character or 51-character name (API) | 400 each; name unchanged | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-35 | H | Edit, deactivate and delete a system permission (API) | Refused; unchanged | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-36 | A | Status, edit and delete through the API (the console does these on the API details page, C-API) | Listing shows inactive and the new description; deleted one gone, GET 404 | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-40 | I | Search the listing for another tenant's permission | Not listed | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-41 | I | Browser sends GET/PUT/status/DELETE for another tenant's permission, and a create on its API | All 404; that permission unchanged | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-42 | I, E | Create a permission with a name another tenant uses | 201: uniqueness is per tenant | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-43 | I | Search the API picker for another tenant's API | "No API found." | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |
| C-PRM-50 | K, L | axe and raw-key scan of /permissions as a read-only admin | No violations; no raw keys | [access.spec.ts](../../web/e2e/tests/console/permissions/access.spec.ts) | ✅ |

### Console › Roles (`C-ROL`)

[Inventory](inventory.md#c6) · specs in [`web/e2e/tests/console/roles/`](../../web/e2e/tests/console/roles/) · 98 cases: 87 ✅, 11 ❌ on 8 tickets (run 2026-12-19).

Scope: create, edit, status, delete, the Permissions, Users and Policies tabs (add, remove, attach, detach), the listing and its filter, system and default role rules. The effect of a grant on a sign-in is checked in C-ROL-57 and C-ROL-71.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-ROL-01 | A | Happy path | Every field, saved as entered | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-02 | B | Required fields empty | Inline error, summary, no request | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-03 | C | Type `read:Users` and `has space!` into Name | Only slug characters stay; capitals are lower-cased, not dropped (`read:users`) | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ❌ [UIX-223](../planning/backlog/14-frontend/UIX-223-slug-inputs-drop-capital-letters.md) |
| C-ROL-04 | D | Boundaries | Name 2/3/20/21, unicode, whitespace-only; description 100/101 | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-05 | D | Boundaries saved by the server | 3 and 20 character names, 100 character description | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-06 | D | Crafted POSTs: 2 and 21 characters, capitals, spaces, unicode, blanks, 101-character description, bad status, no status | Every one answers 400 | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-07 | E | Duplicate name | Refused on the field, nothing created | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-ROL-08 | E | A name differing only by case is the same role | The API refuses it | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-09 | F | Double submit | One POST, one role | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-10 | G, L | Server error | The message is shown, the form keeps its values | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-11 | J | Refresh mid-form | The browser asks first, nothing is created | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-12 | J | Back mid-form | "Discard changes?" keeps or drops the edit; back after create sends no second POST | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-13 | K | Keyboard only | Fill the form and submit without a pointer | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-14 | K | Keyboard only | Choosing a status keeps focus on the field | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-15 | K, L | Axe scan and raw-key check | Empty form, then with the error shown | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-20 | A | Happy path | Change the description and status, saved | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-21 | A | Rename | The new name is saved | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-22 | A | Clear the description | Saved empty | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-23 | B, D | Required and boundary rules on edit | Empty name, 21 characters, 101-character description; no PUT | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-24 | E | Renaming onto another role's name | 409 on the field, role unchanged | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ❌ [UIX-224](../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-ROL-25 | E | Edit a role and save it under its own name | No duplicate error; saved | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-26 | F | Double click Update Role | One PUT | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-27 | G | Server error on update | Shown, the edit stays in the form | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-28 | G, L | Open /roles/<unknown uuid>/edit, /roles/not-a-uuid and the details routes | "Role not found" state, no crash, no raw keys | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-29 | J | Edit, Cancel → Keep editing, Update, reload the edit page, Cancel | Prompt only while dirty; the saved value is shown after the reload | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-30 | K | Keyboard only | Tab to Description, replace, Enter on Update Role | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-31 | K, L | Axe scan and raw-key check | The edit form and the discard dialog | [form.spec.ts](../../web/e2e/tests/console/roles/form.spec.ts) | ✅ |
| C-ROL-40 | A | Deactivate from the row | The dialog explains the effect; toast, badge, saved | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-41 | A | Activate from the row | Toast, saved | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-42 | A | Open the row menu of an active, an inactive, the default and a system role | Only the valid items (default and system: View Details and Edit Role) | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-43 | A | The server refuses what the menu hides | System and default roles cannot be changed, deactivated or deleted | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-44 | A | Details ⋮ → Deactivate Role, then Activate Role | Toasts; API inactive then active | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-45 | A, L | List and details of an inactive role | Status shown as catalog copy ("Inactive") | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-46 | A | Delete from the row | The button waits for the exact name; toast, gone from the list and the API | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-47 | A | Details ⋮ → Delete Role; type the name; Delete | Toast; lands on /roles; API 404 | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-48 | A | Delete a role a user holds | The user no longer lists the role | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-49 | F | Double click on the status confirm | One PUT | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-50 | A, F | Double click on Delete | One DELETE (row and header) | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-51 | J | Open the deactivate and the delete dialogs; Cancel, Escape | No PUT and no DELETE; the role is unchanged | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-52 | G | Server error on status and on delete | Shown, nothing claims success, the role stays | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-53 | K | Keyboard only | Row menu, Deactivate, confirm with the keyboard | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-54 | K | Keyboard only | Type the name, Tab to Delete, Enter | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-55 | K, L | Axe scan and raw-key check | Deactivate dialog, delete dialog and the toast | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-56 | A | Deactivate a role, then POST it to a user's roles | Refused (4xx); not assigned, as the dialog promises | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ❌ [IAM-035](../planning/backlog/05-iam-pdp-grpc-federation/IAM-035-inactive-role-can-still-be-assigned-to-users.md) |
| C-ROL-57 | A | A deactivated role grants nothing | Its holder loses the access on the next sign-in | [status.spec.ts](../../web/e2e/tests/console/roles/status.spec.ts) | ✅ |
| C-ROL-60 | A | Add two permissions of one API | Toast, listed with the API, saved | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-61 | B | Nothing ticked | Add Permissions is disabled and no request is sent; Select all ticks every offered permission | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-62 | A | Role holding one permission; open Add Permission; search | The held permission is not offered; the search narrows the list | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-63 | F | Double click on Add Permissions | One POST | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ❌ [UIX-226](../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-ROL-64 | G | Server error on add | Shown, the dialog keeps the selection | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-65 | J | Tick a permission, Cancel, reopen the dialog | No POST; the dialog starts clean | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-66 | A, F | Remove a permission | Confirm, toast, gone, the permission itself kept | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-67 | G | Server error on remove | Shown, the permission stays listed | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-68 | J | Remove Permission → Escape | No DELETE; still held | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-69 | D | The API limits | An empty list, an invalid id and more than 200 ids are refused; adding a held permission again is harmless | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-70 | A | POST a permission to the super-admin role | Refused (4xx); unchanged | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-71 | A | Grant `user:read` to a role, sign its holder in; remove it, sign in again | 200 on /users, then 403 | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-72 | K | Keyboard only | Open the dialog, pick the API, tick a permission, add | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-73 | K, L | Axe scan and raw-key check | The Permissions tab, the add dialog and the remove dialog | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ✅ |
| C-ROL-74 | K | Open Add Permission; look for the "Select API" combobox by name | The picker has an accessible name | [permissions.spec.ts](../../web/e2e/tests/console/roles/permissions.spec.ts) | ❌ [UIX-227](../planning/backlog/14-frontend/UIX-227-api-picker-combobox-has-no-accessible-name.md) |
| C-ROL-80 | A | Assign a user | Toast, listed on the tab, the user holds the role | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-81 | B | Nothing ticked | Assign is disabled; users already in the role are not offered | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-82 | A | Assign two users at once with the keyboard-free path | One POST per user, both hold the role | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-83 | F | Double click on Assign | One POST per user | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ❌ [UIX-226](../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-ROL-84 | G | Server error on assign | Shown, the dialog keeps the selection | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-85 | J | Tick a user, Cancel | No POST | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-86 | A, F | Remove a user from the role | Confirm, toast, gone; the user and the role are kept | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-87 | G | Server error on remove | Shown, the user stays listed | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-88 | J | Remove from Role → Escape | No DELETE; still listed | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-89 | A | Role with one holder; another role with another holder; reload on the tab | Only this role's holders are listed; the tab survives the reload | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-90 | K | Keyboard only | Open the dialog, search, tick, assign | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ✅ |
| C-ROL-91 | K, L | Axe scan and raw-key check | The Users tab and the assign dialog | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ❌ [UIX-234](../planning/backlog/14-frontend/UIX-234-role-users-and-client-roles-rows-nest-a-button-inside-a-button.md) |
| C-ROL-92 | D | 100 users sort before the target; search it in Assign Users to Role | The 101st user is found and assigned | [users.spec.ts](../../web/e2e/tests/console/roles/users.spec.ts) | ❌ [UIX-225](../planning/backlog/14-frontend/UIX-225-assign-dialogs-list-only-the-first-100-rows.md) |
| C-ROL-100 | A | Attach a policy | Toast, listed, saved, one POST on a double click | [policies.spec.ts](../../web/e2e/tests/console/roles/policies.spec.ts) | ❌ [UIX-226](../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-ROL-101 | B | Nothing chosen | Attach is disabled; an attached policy is not offered again | [policies.spec.ts](../../web/e2e/tests/console/roles/policies.spec.ts) | ✅ |
| C-ROL-102 | A, F | Detach a policy | Confirm, toast, gone; the policy itself is kept | [policies.spec.ts](../../web/e2e/tests/console/roles/policies.spec.ts) | ✅ |
| C-ROL-103 | G | Server error on attach and on detach | Shown, nothing claims success, state unchanged | [policies.spec.ts](../../web/e2e/tests/console/roles/policies.spec.ts) | ✅ |
| C-ROL-104 | J | Attach dialog → Cancel; Detach confirmation → Escape | No POST, no DELETE | [policies.spec.ts](../../web/e2e/tests/console/roles/policies.spec.ts) | ✅ |
| C-ROL-105 | A | Policies tab of super-admin; POST an attach | Read-only note, no Attach or Detach; the server refuses | [policies.spec.ts](../../web/e2e/tests/console/roles/policies.spec.ts) | ✅ |
| C-ROL-106 | J | Click a policy row, browser Back | Opens the policy; Back returns to the Policies tab | [policies.spec.ts](../../web/e2e/tests/console/roles/policies.spec.ts) | ✅ |
| C-ROL-107 | K, L | Axe scan and raw-key check | The Policies tab, the attach dialog and the detach dialog | [policies.spec.ts](../../web/e2e/tests/console/roles/policies.spec.ts) | ✅ |
| C-ROL-120 | A | Search by name and by description; then a miss | One row each; empty state; no raw keys | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-121 | A, J | Filter Status = inactive; reload | Only inactive roles; filter kept after the reload | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-122 | J | Open a row, browser Back | Same filtered list URL and row | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-123 | A | List and details of `registered`, `super-admin` and a custom role | System and Default badges; "System Role", "Default role assigned to new users", "Custom Role" | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-124 | A | A system role's edit form is read-only | The name is disabled and Update Role cannot be pressed | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-125 | A | Details page of a system role | No Edit button and no actions menu | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-126 | K, L | Axe scan and raw-key check | The listing, the row menu and every details tab | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-127 | K | Keyboard only | Tab reaches search, then New Role; Enter opens /roles/create | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-130 | H | Sign in as a `role:read` admin; open /roles, /roles/create, /roles/:id/edit | List visible, no New Role; create and edit show "You don't have access" | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-131 | H | Same admin opens a row menu, the header and the three tabs | Only View Details; no Edit, ⋮, Add Permission, Add Users, Attach policy | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ❌ [UIX-233](../planning/backlog/14-frontend/UIX-233-role-and-client-menus-offer-actions-the-role-cannot-perform.md) |
| C-ROL-132 | H | Same admin's browser sends create, update, status, add permission, attach policy, assign user, delete | Every write 403; nothing changes | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-133 | H | A user holding only `user:read` opens /roles and GETs /roles | "You don't have access"; 403 | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-134 | H | A `role:read` admin assigns super-admin to themselves and adds a permission to their own role | 403 each; nothing granted | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-140 | I | Another tenant's role is not found in this console | Details, edit, listing search | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-141 | I | Browser sends GET (role, permissions, policies), PUT, status, add permission, attach policy, assign user, DELETE for another tenant's role | All 404 (the user assignment 400/404); that role unchanged | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-142 | I | POST another tenant's permission and policy to this tenant's role | 400/404; nothing attached | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |
| C-ROL-143 | I, E | Creating a role with the name another tenant uses succeeds | Uniqueness is per tenant | [access.spec.ts](../../web/e2e/tests/console/roles/access.spec.ts) | ✅ |

### Console › Policies (`C-POL`)

[Inventory](inventory.md#c7) · specs in [`web/e2e/tests/console/policies/`](../../web/e2e/tests/console/policies/) · 106 cases: 90 ✅, 16 ❌, 0 ➖ (run 2026-12-19, [report](reports/2026-12-19-iam/summary.md)). Scope: list, form, the statement editor and document validation (UI and API), status changes, delete, details tabs, history.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-POL-01 | A | happy path: every field and two statements, saved as entered | Toast "Policy created successfully", back on /policies; API returns every field and both statements as entered, document version v1; row shows inactive | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-02 | B | required fields empty: name and version error inline, summary counts them, no request | Inline "Policy name is required" and "Version is required"; summary "2 fields need attention"; aria-invalid; no POST | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-03 | B | an empty action or resource entry names its field: message and aria-invalid, no request | Message and aria-invalid on the empty Resource and Action entries; summary count matches; no POST | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ❌ [UIX-242](../planning/backlog/14-frontend/UIX-242-policy-statement-entry-errors-not-shown.md) |
| C-POL-04 | C | invalid formats: name charset, statement id charset; no request | Name, version and statement-id messages inline; summary "3 fields need attention"; no POST; uppercase refused, `a:b/c\d_e-f` accepted | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-05 | D | boundaries: name 2/3/150/151, unicode, whitespace; version 20/21; description 500/501; sid 128/129 | 2/151/unicode/whitespace names, 21-char version, 501-char description and 129-char sid refused with the rule's message; 3/150, 20, 500, 128 accepted | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-06 | D | boundaries saved by the server: 3 and 150 character names, 20 character version, 500 character description, 128 character sid | 3- and 150-character names, 20-char version, 500-char description, 128-char sid all saved by the server | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-07 | E | duplicate name and version: refused on a field with a 409, nothing created | One POST answers 409; error on a field; still on the form; still one policy | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-08 | E | the name is unique per tenant whatever the version: the same name with another version is refused on the Name field | 409 refused on the Policy Name field with a message naming the name; still one policy | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ❌ [IAM-038](../planning/backlog/05-iam-pdp-grpc-federation/IAM-038-policy-name-unique-regardless-of-version.md) |
| C-POL-09 | F | double submit: one POST, one policy | Exactly one POST; one policy | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-10 | G | server error: the message is shown, the form keeps its values and is re-enabled | Error toast; form keeps its values and is re-enabled; no success toast; no raw keys | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-11 | C, G | a rule only the server enforces (an action with a space) is shown to the user and nothing is saved | The server's reason ("… without spaces") is shown; form keeps values; nothing saved | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ❌ [UIX-244](../planning/backlog/14-frontend/UIX-244-toast-nested-validation-details-render-object-object.md) |
| C-POL-12 | C, G | a malformed MRN resource is refused by the server with its reason; nothing is saved | The server's reason ("… not a valid MRN pattern") is shown; nothing saved | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ❌ [UIX-244](../planning/backlog/14-frontend/UIX-244-toast-nested-validation-details-render-object-object.md) |
| C-POL-13 | J | reload mid-form asks first and writes nothing; Cancel/Back with edits prompts, Keep editing keeps them | beforeunload prompt; Cancel/Back prompts, Keep editing keeps the edit; nothing created | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-14 | J | browser Back after a create sends no second POST and shows an empty form | No second POST; the create form is empty again | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ❌ [UIX-239](../planning/backlog/14-frontend/UIX-239-policy-form-keeps-submitted-values-after-back.md) |
| C-POL-15 | K | keyboard only: Tab through name, version, description, status and the statement, Enter submits | Focus order name → version → description → status → Add Statement → statement id → effect → Add Resource → resource → Add Action → action; Enter submits; policy created | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-16 | K | keyboard only: Add Statement and Add Resource work with Enter, and Effect changes with the arrow keys | Add Statement and Add Resource with Enter; Effect changes with ArrowDown/Enter and keeps focus | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ✅ |
| C-POL-17 | K, L | axe scan and raw-key check: the empty form, then with every error shown | No axe violations (empty form and with errors); no raw keys | [create.spec.ts](../../web/e2e/tests/console/policies/create.spec.ts) | ❌ [UIX-241](../planning/backlog/14-frontend/UIX-241-policy-statement-effect-select-and-remove-buttons-have-no-name.md) |
| C-POL-20 | A | add and remove statements, resources and actions: Remove only offered while more than one remains | Remove only offered while more than one statement remains; entry remove buttons next to extra resources and actions work | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-21 | A | the effect select offers Allow and Deny, and Deny is what is saved | Effect offers Allow and Deny; Deny is saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-22 | A | the statement id is optional: left blank it is omitted from the saved document, not saved as "" | A blank statement id is omitted from the saved document, not stored as "" | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-23 | A | a statement with several resources and actions renders every entry in the editor after a reload of the edit form | The edit form renders every statement, resource, action, sid and effect | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.01 | C | Create refuses unknown effect through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.02 | C | Create refuses missing effect through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.03 | C | Create refuses empty actions through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.04 | C | Create refuses empty action string through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ❌ [IAM-037](../planning/backlog/05-iam-pdp-grpc-federation/IAM-037-policy-document-accepts-empty-action-and-resource-strings.md) |
| C-POL-24.05 | C | Create refuses empty resource string through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ❌ [IAM-037](../planning/backlog/05-iam-pdp-grpc-federation/IAM-037-policy-document-accepts-empty-action-and-resource-strings.md) |
| C-POL-24.06 | C | Create refuses action with a space through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.07 | C | Create refuses empty resources through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.08 | C | Create refuses malformed MRN (too few parts) through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.09 | C | Create refuses malformed MRN (empty segment name) through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.10 | C | Create refuses wrong document version through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.11 | C | Create refuses missing document version through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.12 | C | Create refuses no statements through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.13 | C | Create refuses unknown key (condition) through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.14 | C | Create refuses unknown top-level key through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.15 | C | Create refuses JSON that is not an object through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.16 | C | Create refuses JSON array through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.17 | C | Create refuses statement id with a space through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.18 | C | Create refuses statement id of 129 characters through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.19 | C | Create refuses 101 statements through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.20 | C | Create refuses 101 actions through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-24.21 | C | Create refuses a document over 64 KiB through the API | 400 with the reason; nothing saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-25 | C | the same rules apply to an update: a bad document is refused and the policy and its history stay as they were | Same rules on update: 400 with the reason; policy and history unchanged | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-26 | D | 100 statements, 100 actions and a 128 character statement id are accepted | 201; 100 statements saved | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-27 | C, D | name, version, status and description rules hold on the API: each failing field is named in one 400 | One 400 names name, version, status and description; 21-char version refused | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-27.1 | C, G | a whitespace-only version is refused with a 400 on create and update, not a 500 | 400 on create and update, not 500 | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ❌ [IAM-039](../planning/backlog/05-iam-pdp-grpc-federation/IAM-039-policy-whitespace-version-returns-500.md) |
| C-POL-28 | D | multi-byte text counts as characters: a 500 character description of é is accepted | 201 (500 characters, not bytes) | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-POL-29 | B | the editor sends no request for a statement it can see is invalid, and the API is the only place a malformed MRN is caught | Summary shown; no POST for an empty action entry | [statements.spec.ts](../../web/e2e/tests/console/policies/statements.spec.ts) | ✅ |
| C-POL-40 | A | happy path: change every field and the statements; the update is saved and the previous document goes to history with the reason | Toast; API shows the edit; previous document in history with the reason | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-41 | A | every update adds one history entry; an update without a reason stores none | One history entry per update; reason stored only when given | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-42 | A | the History tab lists each version and View shows that version's document | History tab lists Version 1; View shows that version's document, not "undefined" | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-43 | A | the History tab shows the reason given for the change | The reason is visible in the History tab or the View dialog | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ❌ [UIX-240](../planning/backlog/14-frontend/UIX-240-policy-history-tab-hides-the-change-reason.md) |
| C-POL-44 | B | required fields cleared: name and version errors, no PUT; the name keeps its saved value after Cancel | Required errors; summary "2 fields need attention"; no PUT | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-45 | C, D | formats and boundaries on edit: 151 character name, uppercase, 21 character version, 501 character description, bad sid | Max, format and sid messages; no PUT | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-46 | E | renaming onto another policy's name is refused on the Name field; the policy is unchanged | 409 refused on the Policy Name field; policy unchanged | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ❌ [IAM-038](../planning/backlog/05-iam-pdp-grpc-federation/IAM-038-policy-name-unique-regardless-of-version.md) |
| C-POL-47 | F | double submit: one PUT, one history entry | Exactly one PUT; one history entry | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-48 | G | server error: the edit stays in the form, the policy is unchanged, the button is re-enabled | Error toast; the edit stays in the form; button re-enabled; policy unchanged | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-49 | G | a real 4xx: the server refuses an action with a space and the form keeps the edit | 400 reason toast; form keeps the edit; policy unchanged | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-50 | G, L | an unknown policy id shows "Policy not found" with a way back | "Policy not found" state on edit and details; no crash; no raw keys | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-51 | J | reload with an unsaved edit asks first; Back prompts, Keep editing keeps it, a typed change reason alone counts as an edit | Prompt on reload and Back; a typed reason alone counts as an edit; clean Cancel leaves without prompt | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-52 | K | keyboard only: Tab from the description to the action field, edit it and submit with Enter | Saved | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-53 | K, L | axe scan and raw-key check: the edit form, the discard dialog | No violations; no raw keys | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ❌ [UIX-241](../planning/backlog/14-frontend/UIX-241-policy-statement-effect-select-and-remove-buttons-have-no-name.md) |
| C-POL-54 | H | a system policy's edit form is read-only: the name is disabled, Update Policy cannot be pressed, the warning shows | Name and Update Policy disabled; system warning shown | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-55 | H | a system policy cannot be changed, deactivated or deleted through the API either | 400 on PUT, status and DELETE; policy unchanged | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-56 | H | the details of a system policy hide Edit and the actions menu and say it is a system policy | Edit and actions menu hidden; "System Policy" shown | [edit.spec.ts](../../web/e2e/tests/console/policies/edit.spec.ts) | ✅ |
| C-POL-60 | A | deactivate from the list row: red confirm explains the effect, toast, saved | Dialog explains the effect; toast "Policy status updated to Inactive"; row inactive; API inactive | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-61 | A | activate from the details header, then deactivate again: each saved, the menu offers only the other status | Menu offers only the other status; toast; badge and menu follow the change | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-62 | A | a deactivated policy no longer governs the service it is applied to; reactivated, it does again | Status saved through the API for an applied policy and restored | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-63 | F | double click on the confirm: one PUT | Exactly one PUT | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-64 | J | Cancel and Escape send nothing and leave the status | No PUT; status unchanged | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-65 | G | server error: error toast, no success claimed, the policy stays active | Error toast; no success toast; still active | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-66 | K | keyboard only: row menu → Deactivate Policy → Enter on the confirm | Inactive | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-67 | K, L | axe scan and raw-key check: both confirm dialogs and the toast | No violations; no raw keys | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-68 | A, H | the row menu offers only the valid transition and no write for a system policy | Only valid transitions offered; a system policy row offers View Details only | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-70 | A | from the details page: type-to-confirm, toast, back on the list, gone from the API | Button disabled until the name matches; toast; /policies; API 404 | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-71 | A | from the list row: the row disappears | Toast; row gone; API 404 | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-72 | A | deleting a policy applied to a service and attached to a role detaches it: the service and role remain | Service and role remain; the role no longer lists the policy | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-73 | F | double click on Delete: one DELETE | Exactly one DELETE | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-74 | J | Cancel after typing the name sends nothing; the policy is still there | No DELETE; policy still there | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-75 | G | server error: error toast, still on the details page, the policy remains | Error toast; still on the details page; policy remains | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-76 | K | keyboard only: type the name, Tab to Delete, Enter | Deleted | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-77 | K, L | axe scan and raw-key check: the delete dialog | No violations; no raw keys | [status.spec.ts](../../web/e2e/tests/console/policies/status.spec.ts) | ✅ |
| C-POL-80 | A | search finds a policy by its name; a miss shows the empty state | The policy is found by its name; a miss shows the empty state | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ❌ [UIX-237](../planning/backlog/14-frontend/UIX-237-multi-field-listing-search-requires-every-field-to-match.md) |
| C-POL-81 | A, J | the status filter narrows the list and survives a reload | Only inactive rows; filter kept after reload | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-82 | A | the type filter splits system and custom policies | System filter shows only system rows; regular hides them | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-83 | A, J | a row opens the details page; Back returns to the same filtered list | Same filtered list URL and row | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-84 | A | the details header shows the type, policy version and document version | Custom Policy, policy version, document version v1, description shown | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-85 | A | the Statements tab: summaries, deny overrides, wildcard counts; expand and collapse show the pattern annotations | Summaries, "Overrides allows", wildcard counts; expand shows Global wildcard and namespace annotations; collapse hides them | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-86 | A | the Services tab lists the services the policy is applied to; a service opens; none shows the empty state | Empty state, then the service listed with a "Services (1)" tab; the service opens | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-87 | A | the Roles tab lists the roles the policy is attached to; a role opens on its Policies tab; none shows the empty state | Empty state, then the role listed; it opens on its Policies tab | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-88 | J | the selected tab is in the URL: a reload keeps it | Tab kept after reload | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-89 | K, L | axe scan and raw-key check: the listing, the row menu and every details tab | No violations; no raw keys | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-90 | K | keyboard only: Tab reaches New Policy, Enter opens /policies/create; tabs switch with the arrow keys | Opens /policies/create; arrow keys switch tabs | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ✅ |
| C-POL-91 | K | axe scan: the Services tab rows hold no interactive control inside another | No violations | [details.spec.ts](../../web/e2e/tests/console/policies/details.spec.ts) | ❌ [UIX-234](../planning/backlog/14-frontend/UIX-234-role-users-and-client-roles-rows-nest-a-button-inside-a-button.md) |
| C-POL-100 | H | a policy:read-only admin sees the list and details but not New Policy; create and edit are refused | List and details visible, no New Policy; create and edit show "You don't have access" | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-101 | H | a policy:read-only admin is not offered Edit, status change or Delete in the row menu and the details header | Only View Details offered; no Edit or actions menu | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ❌ [UIX-233](../planning/backlog/14-frontend/UIX-233-role-and-client-menus-offer-actions-the-role-cannot-perform.md) |
| C-POL-102 | H | the same admin's browser sends create, update, status and delete: every write is 403 and nothing changes | Every write 403; nothing changes | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-103 | H | an admin with no policy permission is refused every read route; the console route says so | Every read route 403; the console route is refused | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-104 | H | an admin who may write but has no step-up is refused update, status and delete (policy changes need a fresh MFA) | Create allowed; update, status and delete 403 without step-up | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-105 | H | an admin cannot widen an applied policy beyond what they hold: the update is refused and the document is unchanged | 403 "you cannot grant … because you do not hold it"; document unchanged | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-106 | K | axe scan: the access-denied page | No violations | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-110 | I | another tenant's policy is not found in this console: details, edit, listing search | "Policy not found"; absent from search | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-111 | I | the tenant API answers 404 for another tenant's policy: reads, writes and the sub-routes | All 404; the policy unchanged | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-112 | I | another tenant's policy cannot be applied to this tenant's service | 400/404; not applied | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-113 | I, E | creating a policy with the name another tenant uses succeeds: uniqueness is per tenant | 201: uniqueness is per tenant | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |
| C-POL-114 | I | a policy created here is absent from another tenant's listing | Absent from the other tenant's listing | [access.spec.ts](../../web/e2e/tests/console/policies/access.spec.ts) | ✅ |

### Console › Identity providers (`C-IDP`)

[Inventory](inventory.md#c9) · specs in [`web/e2e/tests/console/identity-providers/`](../../web/e2e/tests/console/identity-providers/) · 79 cases: 69 ✅, 10 ❌ on 8 tickets (run 2026-12-23, [report](reports/2026-12-23-b/summary.md)).

Scope: Create, edit (Auth0, Google, GitHub and SAML forms), activate, deactivate and delete, the listing and its filters, the details page with its Connection, Configuration and Connected Clients tabs (connect and disconnect a client), SAML service provider details and Test Connection.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-IDP-01 | A | Happy path | An Auth0 provider with every field, saved as entered; the secret is never returned | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-02 | A | Happy path | An inactive Google provider needs only its names, no connection details | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-03 | A | Happy path | A GitHub provider takes its OAuth2 endpoints instead of an issuer, and has no token federation | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-04 | A | Happy path | A SAML provider with SSO URL, entity id and certificate | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-05 | B | Required fields empty | Each required field of an active Auth0 provider has its error, the summary counts them, no request | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-06 | B | Required | An active SAML provider needs SSO URL, entity id and certificate; an active GitHub provider its endpoints | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-07 | C | The name field keeps what a provider name can be | Capitals are lower-cased, spaces and symbols dropped | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-08 | C | Invalid formats | Name hyphens, https-only issuer, a Google issuer on another host, bad email domains and scopes; no request | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-09 | C | Invalid SAML values | An http SSO URL and a certificate that is not PEM are refused on the field, no request | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-10 | C | Token federation needs an issuer and at least one audience | It is not offered for GitHub | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-11 | D | Boundaries | Name 2/3/50/51 and display name 1/2/100/101 characters | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-12 | D | Boundaries saved by the server | 3 and 50 character names, 2 and 100 character display names | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-13 | D | Boundary lengths | A 100 character multi-byte display name is accepted, as the form accepts it | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-IDP-14 | D | Boundary lengths | The server enforces the same rules (crafted requests) | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-15 | E | Duplicate name | Refused on the Name field with a 409, nothing created | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ❌ [UIX-303](../planning/backlog/14-frontend/UIX-303-duplicate-provider-name-or-issuer-409-is-a-toast-only.md) |
| C-IDP-16 | E | The built-in provider's name is taken | The same issuer and client id twice are two providers; a display name is not unique | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-17 | F | Double submit | One POST, one provider | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-18 | G, L | Server error | The message is shown, the form keeps its values, the button is usable again | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-19 | J | Refresh mid-form | The browser asks first, nothing is created | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-20 | J | Back mid-form | "Discard changes?" keeps or drops the edit; back after create sends no second POST | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-21 | K | Keyboard only | Tab through name, display name, provider, status and submit an inactive provider with Enter | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-22 | K | Keyboard only | Choosing a status or a provider with the keys keeps focus on the select | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ❌ [UIX-300](../planning/backlog/14-frontend/UIX-300-status-select-drops-focus-after-a-keyboard-choice-in-flow-and-provider-forms.md) |
| C-IDP-23 | K, L | Axe scan and raw-key check | The form for every provider kind, with errors | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-24 | A | Happy path or action | "Allow registration" switched off on the form is saved as off | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ❌ [IDP-042](../planning/backlog/06-idp-users-privacy/IDP-042-create-identity-provider-ignores-allow-registration-false.md) |
| C-IDP-25 | E | A duplicate issuer is refused on the Issuer field with a 409 | The issuer is unique per tenant | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ❌ [UIX-303](../planning/backlog/14-frontend/UIX-303-duplicate-provider-name-or-issuer-409-is-a-toast-only.md) |
| C-IDP-26 | D | Boundary lengths | A whitespace-only display name is refused by the form and by the server | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ❌ [IDP-043](../planning/backlog/06-idp-users-privacy/IDP-043-identity-provider-display-name-of-blanks-is-accepted.md) |
| C-IDP-27 | A | Happy path or action | A SAML provider with an Email Attribute is saved with it | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ❌ [UIX-304](../planning/backlog/14-frontend/UIX-304-saml-email-attribute-field-is-refused-by-the-server.md) |
| C-IDP-30 | A | Happy path | Change the display name, status, registration policy and scopes | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-31 | A | A blank client secret keeps the stored one | The provider stays valid and active after an edit | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-32 | B, D | Required and boundary rules on edit | Empty name, 51 characters, empty issuer, 101-character display name; no PUT | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-33 | E | Renaming onto another provider's name | 409 on the Name field, the provider unchanged | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ❌ [UIX-303](../planning/backlog/14-frontend/UIX-303-duplicate-provider-name-or-issuer-409-is-a-toast-only.md) |
| C-IDP-34 | E, F | Saving a provider under its own name is not a duplicate | A double click sends one PUT | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-35 | G | Server error on update | Shown, the edit stays in the form | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-36 | L | Translation keys | An unknown provider id shows "Identity provider not found" on the page and on the edit form | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-37 | J | Back with an unsaved edit asks first | Saving, then reloading shows the saved value | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-38 | A | The built-in system provider | The form warns, fields are disabled and Update cannot be pressed | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-39 | K, L | Axe scan and raw-key check | The edit form and the discard dialog | [form.spec.ts](../../web/e2e/tests/console/identity-providers/form.spec.ts) | ✅ |
| C-IDP-50 | A | Deactivate from the row | The dialog explains the effect; Cancel writes nothing; toast, badge, saved | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-51 | A, F | Activate from the row | Double click sends one PUT; toast, badge, saved | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-52 | A | Deactivate and activate from the details header | The badge follows | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-53 | C | Invalid formats | Activating a provider whose connection is incomplete is refused by the server | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-54 | A | Happy path or action | The row menu offers only what is valid for the provider (custom active, custom inactive, built-in system) | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-55 | A | The server refuses what the menu hides | The built-in provider cannot be deactivated, edited into something else or deleted | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-56 | L | Translation keys | The status is shown as a translated label, not the raw enum | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-57 | A, F | Delete from the row | The button waits for the exact name; toast, gone from the list and the API | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-58 | A, E | Delete from the details header lands on the listing | The name is free again | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-59 | A | Happy path or action | Deleting a provider that clients use removes the connection and keeps the clients | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-60 | G | Server errors on activate, deactivate and delete | Shown, nothing claims success, the provider is unchanged | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-61 | G | Server error | A real 4xx on status (provider deleted elsewhere) is shown to the user | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-62 | J | Reload with a confirm dialog open closes it and writes nothing | Back after deleting sends no second DELETE | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-63 | K | Keyboard only | Open the row menu, choose Deactivate, Escape closes the dialog and focus stays on the page | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-64 | K, L | Axe scan and raw-key check | The delete dialog and the header menu | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-65 | K, L | Axe scan and raw-key check | The Deactivate and Activate dialogs | [status.spec.ts](../../web/e2e/tests/console/identity-providers/status.spec.ts) | ✅ |
| C-IDP-70 | A | Search finds a provider by name and display name | A miss shows the empty state | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-71 | J | Reload and Back | The Status, Type and Provider filters narrow the list and survive a reload | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-72 | L | Translation keys | A row shows the display name, a System badge for the built-in provider, the provider and the status | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-73 | J | A row opens the details page | Back returns to the same filtered list | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-74 | K | Keyboard only | Tab reaches search, then New Provider; Enter opens the form | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-75 | K, L | Axe scan and raw-key check | The listing and its row menu | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-80 | A | Happy path or action | The header and the Connection tab show the identifiers, the issuer, the callback URL and the connection fields | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-81 | J | Reload and Back | The Configuration and Connected Clients tabs render and survive a reload with their tab | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-82 | A | A SAML provider shows its service provider details | Copy XML and Download are offered, a failed load can be retried | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-83 | L | Translation keys | An unknown provider id shows "Identity Provider not found", no crash, no raw keys | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-90 | A | Connect a client | The dialog lists clients, Connect is disabled until one is ticked; toast, row, the client holds the connection | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-91 | A | Select All and Deselect All move every listed client | The count follows | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-92 | A, F | Disconnect | The dialog explains it; Cancel writes nothing; Disconnect answers with a toast; the client is kept | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-93 | G | Server errors on connect and disconnect | Shown, nothing claims success, nothing changes | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-94 | K | Keyboard only | Open the connect dialog with Enter and close it with Escape; focus returns to the button | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-95 | A, G | Test Connection with a passing probe lists every check as passed | With a failing one, the failed checks and their errors | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-96 | G | Test Connection against an issuer the server cannot reach shows a failure, not a success | A 500 is shown too | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ✅ |
| C-IDP-97 | F | Double click Connect | One POST per client | [details.spec.ts](../../web/e2e/tests/console/identity-providers/details.spec.ts) | ❌ [UIX-296](../planning/backlog/14-frontend/UIX-296-resend-assign-roles-and-connect-client-accept-a-second-click.md) |
| C-IDP-110 | H | An idp:read-only admin sees the list but not New Provider | The create and edit routes are refused | [access.spec.ts](../../web/e2e/tests/console/identity-providers/access.spec.ts) | ✅ |
| C-IDP-111 | H | Permission denied for a lesser role | An idp:read-only admin is not offered Edit, status, Delete, Connect a client or Disconnect | [access.spec.ts](../../web/e2e/tests/console/identity-providers/access.spec.ts) | ❌ [UIX-298](../planning/backlog/14-frontend/UIX-298-menus-headers-and-tabs-offer-actions-the-role-cannot-perform-flows-providers-branding-invites.md) |
| C-IDP-112 | H | Permission denied for a lesser role | Writes from an idp:read-only session are refused by the server (403), nothing changes | [access.spec.ts](../../web/e2e/tests/console/identity-providers/access.spec.ts) | ✅ |
| C-IDP-113 | H | A user with no provider permissions cannot read providers either | The route says so | [access.spec.ts](../../web/e2e/tests/console/identity-providers/access.spec.ts) | ✅ |
| C-IDP-114 | H | An idp:create admin cannot use Test Connection as a probe without the permission | The route needs idp:create | [access.spec.ts](../../web/e2e/tests/console/identity-providers/access.spec.ts) | ✅ |
| C-IDP-115 | K | Keyboard only and axe | Axe scan of the read-only listing | [access.spec.ts](../../web/e2e/tests/console/identity-providers/access.spec.ts) | ✅ |
| C-IDP-120 | I | Another tenant's provider is not found in this console | Details, edit; every request answers 404 and nothing changes | [access.spec.ts](../../web/e2e/tests/console/identity-providers/access.spec.ts) | ✅ |
| C-IDP-121 | I | Another tenant's client cannot be connected to this tenant's provider | Names and issuers are unique per tenant | [access.spec.ts](../../web/e2e/tests/console/identity-providers/access.spec.ts) | ✅ |
| C-IDP-125 | E | Name and issuer uniqueness per tenant | A provider cannot be created in another tenant from the root console; the indexes are `(tenant, name)` and `(tenant, issuer)`. C-IDP-121 shows the other tenant has its own `maintainerd` provider. | — | ➖ |
| C-IDP-126 | A | Social and enterprise sign-in through a provider | The federation round trip needs an upstream IdP and is an identity-app case (I-LGN). | — | ➖ |

### Console › Registration flows (`C-REG`)

[Inventory](inventory.md#c10) · specs in [`web/e2e/tests/console/registration-flows/`](../../web/e2e/tests/console/registration-flows/) · 75 cases: 68 ✅, 7 ❌ on 7 tickets (run 2026-12-23, [report](reports/2026-12-23-b/summary.md)).

Scope: Create, edit, activate, deactivate and delete, the Roles tab (assign, remove), the listing and its filters, the details page and the registration link card. Roles on a flow can only be custom roles the author holds, so those cases sign in as a holder of one.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-REG-01 | A | Happy path | Every field and a role, saved as entered, the details page opens | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-02 | A | Happy path with defaults | Only name and client; Active, no roles, username and password only | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-03 | B | Required fields empty | Name and Client each show their error, the summary counts two, no request | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-04 | C | The name field turns what is typed into a slug | Spaces become hyphens, capitals are lower-cased, other characters drop | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-05 | C | Invalid name patterns | A leading, trailing or doubled separator is refused on the field, no request | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-06 | D | Boundaries | Name 1/2/100/101 characters; description 500/501; whitespace-only name | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-07 | D | Boundaries saved by the server | A 2 and a 100 character name, a 500 character description | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-09 | D | A one character name | The form asks for two, the server accepts one (the limits differ) | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-10 | E | Duplicate name | Refused on the Name field with a 409, nothing created | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-11 | E | The name is unique per tenant | Another flow's name cannot be taken, a system flow's name either | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-12 | F | Double submit | One POST, one flow | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-13 | G, L | Server error | The message is shown, the form keeps its values, the button is usable again | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-14 | G | Server error | A role the server refuses (a system role) is shown to the user, the form keeps its values | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ❌ [UIX-299](../planning/backlog/14-frontend/UIX-299-registration-flow-form-offers-system-roles-the-server-refuses.md) |
| C-REG-15 | G | Server error | A real 4xx (system role chosen, if it is offered) is shown on the form and nothing is created | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-16 | J | Refresh mid-form | The browser asks first, nothing is created | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-17 | J | Back mid-form | "Discard changes?" keeps or drops the edit; back after create sends no second POST | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-18 | K | Keyboard only | Name, status, description, switch and checkboxes reachable in order; Enter on Create submits | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-19 | K | Keyboard only | The status select opens and closes with the keys and keeps focus | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ❌ [UIX-300](../planning/backlog/14-frontend/UIX-300-status-select-drops-focus-after-a-keyboard-choice-in-flow-and-provider-forms.md) |
| C-REG-20 | K, L | Axe scan and raw-key check | The empty form, with errors, with the client list open | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-21 | A | Happy path or action | The picked client stays visible in the Client select, also when the unfiltered list does not contain it | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-22 | D | Boundary lengths | A description of 500 multi-byte characters is accepted, as the form accepts it | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-REG-23 | D | The server enforces the same rules (crafted requests) | Name, description, status, client, fields, roles | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-30 | A | Happy path | Change the description, status, verification and required fields, saved | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-31 | A | Saving without changes keeps the stored behaviour | Verification, required fields and roles are not wiped | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-32 | A | Rename | The new name is saved and the rename warning is shown first | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-33 | B, D | Required and boundary rules on edit | Empty name, 101 characters, 501-character description; no PUT | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-34 | E | Renaming onto another flow's name | 409 on the Name field, the flow unchanged | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-35 | E | Duplicates and uniqueness | Saving a flow under its own name is not a duplicate | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-36 | F | Double click Update Registration Flow | One PUT | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-37 | G | Server error on update | Shown, the edit stays in the form | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-38 | L | Translation keys | An unknown flow id shows "Registration flow not found" on the page and on the edit form | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-39 | J | Back with an unsaved edit asks first | Saving, then reloading shows the saved value | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-40 | A | A system flow | The name is fixed, the form warns and Update is disabled | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-41 | K | Keyboard only | Tab to Description, replace, Enter on Update | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-42 | K, L | Axe scan and raw-key check | The edit form and the discard dialog | [form.spec.ts](../../web/e2e/tests/console/registration-flows/form.spec.ts) | ✅ |
| C-REG-50 | A | Deactivate from the row | Confirm dialog, toast, badge, saved; an inactive flow cannot be named by an invitation | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-51 | A, F | Activate from the row | Toast, badge, saved | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-52 | A | Deactivate and activate from the details header | The badge follows | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-53 | A | Happy path or action | The row menu offers only what is valid for the flow (custom active, custom inactive, system) | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-54 | A | The server refuses what the menu hides | A system flow cannot be deactivated, changed or deleted | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-55 | L | Translation keys | The status is shown as a translated label, not the raw enum | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-56 | A, F | Delete from the row | The button waits for the exact name; toast, gone from the list and the API | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-57 | A | Happy path or action | Delete from the details header lands on the listing | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-58 | E | Duplicates and uniqueness | A deleted flow's name is free again | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-59 | G | Server errors on activate, deactivate and delete | Shown, nothing claims success, the flow is unchanged | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-60 | G | Server error | A real 4xx on status (flow deleted elsewhere) is shown to the user | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-61 | J | Reload with a confirm dialog open closes it and writes nothing | Back after deleting sends no second DELETE | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-62 | K | Keyboard only | Open the row menu, choose Deactivate, Escape closes the dialog and focus stays on the page | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-63 | K, L | Axe scan and raw-key check | The delete dialog and the header menu | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-65 | K, L | Axe scan and raw-key check | The Deactivate and Activate dialogs | [status.spec.ts](../../web/e2e/tests/console/registration-flows/status.spec.ts) | ✅ |
| C-REG-70 | A | Assign a role | The dialog lists custom roles only, the toast, the row, the API | [roles.spec.ts](../../web/e2e/tests/console/registration-flows/roles.spec.ts) | ✅ |
| C-REG-71 | B | Nothing selected | Assign Roles is disabled, so no request can be sent | [roles.spec.ts](../../web/e2e/tests/console/registration-flows/roles.spec.ts) | ✅ |
| C-REG-72 | A | Select All selects the roles that are listed, and only those | Deselect All clears them | [roles.spec.ts](../../web/e2e/tests/console/registration-flows/roles.spec.ts) | ❌ [UIX-301](../planning/backlog/14-frontend/UIX-301-assign-roles-select-all-picks-roles-the-list-hides.md) |
| C-REG-73 | A | Remove a role | The dialog names it, Cancel writes nothing, Remove answers with a toast and the API | [roles.spec.ts](../../web/e2e/tests/console/registration-flows/roles.spec.ts) | ✅ |
| C-REG-74 | G | Server error on assign and on remove | Shown, nothing claims success, nothing changes | [roles.spec.ts](../../web/e2e/tests/console/registration-flows/roles.spec.ts) | ✅ |
| C-REG-75 | C | The server holds the rules the dialog states | System roles, a 51-role payload, an unknown role and a duplicate are refused | [roles.spec.ts](../../web/e2e/tests/console/registration-flows/roles.spec.ts) | ✅ |
| C-REG-76 | K, L | Axe scan and raw-key check | The Roles tab with a role and the row menu | [roles.spec.ts](../../web/e2e/tests/console/registration-flows/roles.spec.ts) | ❌ [UIX-302](../planning/backlog/14-frontend/UIX-302-flow-role-rows-and-branding-cards-nest-a-button-inside-a-button.md) |
| C-REG-77 | F | Double click Assign Roles | One POST | [roles.spec.ts](../../web/e2e/tests/console/registration-flows/roles.spec.ts) | ❌ [UIX-296](../planning/backlog/14-frontend/UIX-296-resend-assign-roles-and-connect-client-accept-a-second-click.md) |
| C-REG-90 | A | Search finds a flow by name and by description | A miss shows the empty state | [listing.spec.ts](../../web/e2e/tests/console/registration-flows/listing.spec.ts) | ✅ |
| C-REG-91 | J | Reload and Back | The Status and Type filters narrow the list and survive a reload | [listing.spec.ts](../../web/e2e/tests/console/registration-flows/listing.spec.ts) | ✅ |
| C-REG-92 | L | Translation keys | A row shows the name, a System badge for the system flow, the description and a copy button | [listing.spec.ts](../../web/e2e/tests/console/registration-flows/listing.spec.ts) | ✅ |
| C-REG-93 | J | A row opens the details page | Back returns to the same filtered list | [listing.spec.ts](../../web/e2e/tests/console/registration-flows/listing.spec.ts) | ✅ |
| C-REG-94 | K | Keyboard only | Tab reaches search, then New Registration Flow; Enter opens the form | [listing.spec.ts](../../web/e2e/tests/console/registration-flows/listing.spec.ts) | ✅ |
| C-REG-95 | K, L | Axe scan and raw-key check | The listing and its row menu | [listing.spec.ts](../../web/e2e/tests/console/registration-flows/listing.spec.ts) | ✅ |
| C-REG-100 | A | Happy path or action | The header and the Overview tab show the client, status, behaviour and the registration link | [listing.spec.ts](../../web/e2e/tests/console/registration-flows/listing.spec.ts) | ✅ |
| C-REG-102 | A | Happy path or action | A system flow has no registration link and says why | [listing.spec.ts](../../web/e2e/tests/console/registration-flows/listing.spec.ts) | ✅ |
| C-REG-103 | J | Reload and Back | The Roles tab and the active tab survive a reload | [listing.spec.ts](../../web/e2e/tests/console/registration-flows/listing.spec.ts) | ✅ |
| C-REG-110 | H | A registration-flow:read-only admin sees the list but not New Registration Flow | The create and edit routes are refused | [access.spec.ts](../../web/e2e/tests/console/registration-flows/access.spec.ts) | ✅ |
| C-REG-111 | H | Permission denied for a lesser role | A registration-flow:read-only admin is not offered Edit, status, Delete, Assign Role or Remove Role | [access.spec.ts](../../web/e2e/tests/console/registration-flows/access.spec.ts) | ❌ [UIX-298](../planning/backlog/14-frontend/UIX-298-menus-headers-and-tabs-offer-actions-the-role-cannot-perform-flows-providers-branding-invites.md) |
| C-REG-112 | H | Permission denied for a lesser role | Writes from a registration-flow:read-only session are refused by the server (403), nothing changes | [access.spec.ts](../../web/e2e/tests/console/registration-flows/access.spec.ts) | ✅ |
| C-REG-113 | H | A user with no flow permissions cannot read flows either | The route says so | [access.spec.ts](../../web/e2e/tests/console/registration-flows/access.spec.ts) | ✅ |
| C-REG-114 | H | Permission denied for a lesser role | A lesser admin cannot grant a flow a role they lack, or raise their own access through a flow | [access.spec.ts](../../web/e2e/tests/console/registration-flows/access.spec.ts) | ✅ |
| C-REG-115 | K | Keyboard only and axe | Axe scan of the read-only listing | [access.spec.ts](../../web/e2e/tests/console/registration-flows/access.spec.ts) | ✅ |
| C-REG-120 | I | Another tenant's flow is not found in this console | Details, edit; every request answers 404 and nothing changes | [access.spec.ts](../../web/e2e/tests/console/registration-flows/access.spec.ts) | ✅ |
| C-REG-121 | I | Cross-tenant isolation | A flow cannot be built on another tenant's client, or given another tenant's role | [access.spec.ts](../../web/e2e/tests/console/registration-flows/access.spec.ts) | ✅ |
| C-REG-125 | E | Name uniqueness per tenant | A flow cannot be created in another tenant from the root console; the unique index is `(tenant, name)` and C-REG-11 shows the system flow's name is taken here while the other tenant has its own. | — | ➖ |
| C-REG-126 | A | Sign up through a flow's registration link | Self-registration is off in the root tenant (tenant setting Security › Registration, shared by every spec): the link opens the sign-in page. Not changed from a QA lane. | — | ➖ |

### Console › Invites (`C-INV`)

[Inventory](inventory.md#c11) · specs in [`web/e2e/tests/console/invites/`](../../web/e2e/tests/console/invites/) · 50 cases: 41 ✅, 9 ❌ on 8 tickets (run 2026-12-23, [report](reports/2026-12-23-b/summary.md)).

Scope: The Invite User form, resend, revoke, the listing and details, and the invitation as the invitee lives it (the mailed link, the identity app's accept page). Mail is read from the stack's test SMTP sink (`web/e2e/lib/qa/mail.ts`).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-INV-01 | A | Happy path | Send an invitation; toast, listed as pending, the mail carries the signed link | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-02 | B | Required | An empty email shows its own error and the summary, sends nothing | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-03 | C | Invalid formats | Each malformed address is refused on the field, nothing is sent | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-04 | D | Boundaries | A 100 character address is sent and saved; 101 is refused; padding is trimmed | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-05 | D | The server enforces the same limits (crafted requests) | Length 2 and 101, no @, blank, a space, a non-ASCII local part | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-06 | F | Double click Send Invite | One POST, one invitation, one mail | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-07 | G, L | Server error | The toast says so, the form keeps the address and can be sent again | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-08 | G | Server error | A real 4xx (101 characters) is shown to the user and nothing claims success | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-09 | G | Server error | A delivery failure is reported and leaves no pending invitation behind | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-10 | F, G | A failed Send Invite is sent once | The console does not replay a write after a 5xx | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ❌ [UIX-295](../planning/backlog/14-frontend/UIX-295-a-failed-write-is-sent-twice-mutations-retry-on-5xx.md) |
| C-INV-11 | E | Duplicates and uniqueness | Inviting an address that already has a pending invitation does not create a second live link | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ❌ [IDP-039](../planning/backlog/06-idp-users-privacy/IDP-039-second-invitation-to-the-same-address-creates-another-live-link.md) |
| C-INV-12 | J | Refresh mid-form | The browser asks first and nothing is sent | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-13 | J | Back mid-form | "Discard changes?" keeps or drops the address; back after sending sends no second invitation | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-14 | K | Keyboard only | Type the address, Tab through the fields and press Enter on Send Invite | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-15 | K | Keyboard only | The registration flow select opens, moves and closes with the keys and keeps focus | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-16 | K, L | Axe scan and raw-key check | The empty form, with the error shown, and the email-not-configured alert | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-17 | K, L | Keyboard only and axe | Without a mail provider the form warns and offers "Configure email delivery" | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ✅ |
| C-INV-18 | E | Duplicates and uniqueness | An address differing only by case is the same address | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ❌ [IDP-039](../planning/backlog/06-idp-users-privacy/IDP-039-second-invitation-to-the-same-address-creates-another-live-link.md) |
| C-INV-19 | E | Duplicates and uniqueness | Inviting an address that already belongs to a user of the tenant is refused | [form.spec.ts](../../web/e2e/tests/console/invites/form.spec.ts) | ❌ [IDP-040](../planning/backlog/06-idp-users-privacy/IDP-040-invite-accepts-the-address-of-an-existing-user.md) |
| C-INV-20 | A | Search finds an invitation by address | A miss shows the empty state | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-21 | J | Reload and Back | The status filter narrows the list and survives a reload | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-22 | L | Translation keys | The empty list says "No invitations yet" | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-23 | L | Translation keys | Every status is a translated label and only a pending invitation offers Resend and Revoke | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-24 | J | A row opens the details page | Back returns to the same filtered list | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-25 | K | Keyboard only | Tab reaches search, then Invite User; Enter opens /invites/create | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-30 | A | Happy path or action | A pending invitation shows its address, status, flow, dates and the Resend action | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-31 | L | Translation keys | An unknown invitation id shows "Invitation not found", no crash, no raw keys | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-32 | A | Happy path or action | A revoked invitation has no actions on its details page | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-40 | A | Resend from the row | No confirm, the toast, a second mail with a fresh link | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-41 | F | Resend from the details header | A double click sends one POST and one mail | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ❌ [UIX-296](../planning/backlog/14-frontend/UIX-296-resend-assign-roles-and-connect-client-accept-a-second-click.md) |
| C-INV-42 | A | Revoke from the row | The dialog names the address; Cancel writes nothing; Revoke answers with a toast, the badge and the API | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-43 | F | Revoke from the details header | A double click on Revoke sends one DELETE | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-44 | G | A revoked invitation cannot be revoked or resent again | The API answers a 4xx | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-45 | G | Server error on resend and on revoke | Shown, nothing claims success, the invitation stays pending | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-46 | G | Server error | A real 4xx on resend (already revoked elsewhere) is shown to the user | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-47 | J | Reload with the revoke dialog open closes it and writes nothing | Back after revoking sends no second DELETE | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-48 | K, L | Keyboard only | Open the row menu, choose Revoke, scan the dialog, Escape cancels and writes nothing | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-49 | K, L | Axe scan and raw-key check | The listing, the row menu and the details menu | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-50 | K | Keyboard only | After Escape on the revoke dialog focus stays on the page, not on the body | [actions.spec.ts](../../web/e2e/tests/console/invites/actions.spec.ts) | ✅ |
| C-INV-60 | A | Accept in the identity app | The invitee sets a password, completes the profile step and is sent to the flow's callback | [accept.spec.ts](../../web/e2e/tests/console/invites/accept.spec.ts) | ✅ |
| C-INV-61 | A | A revoked invitation's link stops working | A resent invitation's old link too | [accept.spec.ts](../../web/e2e/tests/console/invites/accept.spec.ts) | ✅ |
| C-INV-62 | A | The registration flow select lists only active flows and its client's redirect URIs | A callback of another client is refused | [accept.spec.ts](../../web/e2e/tests/console/invites/accept.spec.ts) | ✅ |
| C-INV-63 | A | A flow invitation is sent from the form | The flow and the chosen callback are saved with it | [accept.spec.ts](../../web/e2e/tests/console/invites/accept.spec.ts) | ✅ |
| C-INV-64 | A | An accepted invitation | The user exists, verified, with the invited roles; the console shows it accepted; the link is spent | [accept.spec.ts](../../web/e2e/tests/console/invites/accept.spec.ts) | ✅ |
| C-INV-65 | A | Happy path or action | The details page of a flow invitation names the flow, as the listing does | [accept.spec.ts](../../web/e2e/tests/console/invites/accept.spec.ts) | ❌ [IDP-041](../planning/backlog/06-idp-users-privacy/IDP-041-invite-details-omit-the-registration-flow.md) |
| C-INV-80 | H | An admin without user:invite is refused /invites, /invites/create and an invitation's page | The server answers 403 to every request | [access.spec.ts](../../web/e2e/tests/console/invites/access.spec.ts) | ✅ |
| C-INV-81 | H | Permission denied for a lesser role | The Invitations tab is not offered to an admin without user:invite | [access.spec.ts](../../web/e2e/tests/console/invites/access.spec.ts) | ❌ [UIX-298](../planning/backlog/14-frontend/UIX-298-menus-headers-and-tabs-offer-actions-the-role-cannot-perform-flows-providers-branding-invites.md) |
| C-INV-82 | H | An inviter cannot hand out roles they do not hold | A flow with a role the inviter lacks is refused | [access.spec.ts](../../web/e2e/tests/console/invites/access.spec.ts) | ✅ |
| C-INV-90 | I | Another tenant's invitation is not found in this console | Details, list, search; every request answers 404 and nothing changes | [access.spec.ts](../../web/e2e/tests/console/invites/access.spec.ts) | ✅ |
| C-INV-91 | I | Cross-tenant isolation | An invitation cannot name another tenant's registration flow | [access.spec.ts](../../web/e2e/tests/console/invites/access.spec.ts) | ✅ |
| C-INV-95 | E | Uniqueness per tenant | Nothing about an invitation is unique per tenant: the same address may be invited in two tenants, and the root console cannot create an invitation in another one (C-INV-90 covers the isolation). | — | ➖ |
| C-INV-96 | D | Unicode and whitespace-only addresses | The address is the only text field: a blank is C-INV-02, a space or a non-ASCII local part is C-INV-03 and, crafted, C-INV-05; length is C-INV-04. There is no multi-byte free text to count. | — | ➖ |

### Console › Branding (`C-BRD`)

[Inventory](inventory.md#c12) · specs in [`web/e2e/tests/console/branding/`](../../web/e2e/tests/console/branding/) · 62 cases: 55 ✅, 7 ❌ on 4 tickets (run 2026-12-23, [report](reports/2026-12-23-b/summary.md)).

Scope: The Themes grid, the template form (create, edit, logo upload), the details page, activate, restore defaults and delete, and the hosted login showing the active theme. Activation and restore run in turn (one active theme per tenant). Email and SMS templates belong to C-TPL.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-BRD-01 | A | Happy path | Every text field, saved as entered; the template starts inactive | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-02 | A | Happy path with defaults | Only a name; the console label defaults, nothing else is invented | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-03 | B | Required | An empty name shows its error and the summary, sends nothing | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-04 | C | Invalid formats | Every URL field refuses a non-http(s) address on the field, no request | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-05 | C | The logo file | Only PNG, JPEG or WebP up to 256 KB; the upload is saved and served | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-06 | D | Boundaries | Name 1/2/100/101 characters; company, labels and detail 255/256; URLs 2048/2049 | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-07 | D | Boundaries saved by the server | A 2 and a 100 character name, 255 character company, a 2048 character URL | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-08 | D | Boundary lengths | 255 multi-byte characters in the company name are accepted, as the form accepts them | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-BRD-09 | D | The server enforces the same limits (crafted requests) | Lengths, URL schemes, layout | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-10 | B | Required fields empty | The server requires a name, as the form does | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ❌ [PLT-053](../planning/backlog/07-platform-infra/PLT-053-branding-template-name-is-neither-required-nor-unique.md) |
| C-BRD-11 | E | Duplicate name | A second template with the same name is refused on the field, case included | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ❌ [PLT-053](../planning/backlog/07-platform-infra/PLT-053-branding-template-name-is-neither-required-nor-unique.md) |
| C-BRD-12 | F | Double submit | One POST, one template | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-13 | G, L | Server error | The message is shown, the form keeps its values, the button is usable again | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-14 | J | Refresh mid-form | The browser asks first, nothing is created | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-15 | J | Back mid-form | "Discard changes?" keeps or drops the edit; back after create sends no second POST | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-16 | K | Keyboard only | Type the name, Tab to Company name, submit with Enter on Create Template | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-17 | K, L | Axe scan and raw-key check | The empty form, with the error shown, the logo upload mode and a theme section | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-20 | A | Happy path | Change the name, company and links; the template stays inactive | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-21 | A | Clearing a field saves it empty | A link can be removed | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-22 | B, D | Required and boundary rules on edit | Empty name, 101 characters, a bad URL; no PUT | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-23 | E | Duplicates and uniqueness | Renaming onto another template's name is refused on the field, the template unchanged | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ❌ [PLT-053](../planning/backlog/07-platform-infra/PLT-053-branding-template-name-is-neither-required-nor-unique.md) |
| C-BRD-24 | E, F | Saving a template under its own name is fine | A double click sends one PUT | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-25 | G | Server error on update | Shown, the edit stays in the form | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-26 | L | Translation keys | An unknown template id shows "Branding not found", no crash, no raw keys | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-27 | J | Back with an unsaved edit asks first | Saving, then reloading shows the saved value | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-28 | A | A system template | The name is fixed and the form says the template cannot be deleted | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-29 | K, L | Axe scan and raw-key check | The edit form and the discard dialog | [form.spec.ts](../../web/e2e/tests/console/branding/form.spec.ts) | ✅ |
| C-BRD-30 | A | Search finds a template by name and by company | A miss shows "No matching templates" | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-31 | L | Translation keys | The empty grid says "No branding templates" | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-32 | L | A card shows the name, the company, the layout and an Active or Inactive badge | System templates are marked | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-33 | A | Happy path or action | The card menu offers only what is valid for the template (custom, system) | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-34 | A | The server refuses what the menu hides | A system template cannot be deleted | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-35 | J | A card opens the details page | Back returns to the same filtered grid | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-36 | K | Keyboard only | Tab reaches the search, then New Template; Enter opens the form | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-37 | K, L | Axe scan and raw-key check | The grid and a card menu | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ❌ [UIX-302](../planning/backlog/14-frontend/UIX-302-flow-role-rows-and-branding-cards-nest-a-button-inside-a-button.md) |
| C-BRD-40 | A | Happy path or action | The header and tabs show the type, status, assets, login template and theme tokens | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-41 | A | Happy path or action | The details of a system template say so and offer Restore, not Delete | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-42 | A, F | Delete from the card | The button waits for the exact name; toast, gone from the grid and the API | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-43 | A | Happy path or action | Delete from the details header lands on the themes grid | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-44 | A | Happy path or action | Deleting a template a client uses returns the client to the tenant's active branding | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-45 | G | Server error on delete | Shown, nothing claims success, the template is kept | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-46 | G | Server error | A real 4xx on delete (template deleted elsewhere) is shown to the user | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-47 | J | Reload with the delete dialog open closes it and writes nothing | Back after deleting sends no second DELETE | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-48 | K, L | Axe scan and raw-key check | The delete dialog and the header menu | [actions.spec.ts](../../web/e2e/tests/console/branding/actions.spec.ts) | ✅ |
| C-BRD-60 | A, F | Activate from the card | The dialog says what happens; Cancel writes nothing; the toast, the badges and the API follow | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-61 | A | Activate from the details header | The active template offers no second activation | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-62 | A | The hosted login shows the active theme | Its identity label and details appear on the sign-in page; the previous theme returns with it | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-63 | A | Happy path or action | The console shows the active theme's logo label in its top bar | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-64 | A, F | Restore defaults on a system template | The dialog explains it; the edit is undone, the active selection kept | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-65 | A | Restore is for system templates only | The server refuses a custom template | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-66 | G | Server errors on activate and restore | Shown, nothing claims success, nothing changes | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-67 | G | Server error | A real 4xx on activate (template deleted elsewhere) is shown to the user | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-68 | K | Keyboard only | In the card menu the keys reach Set as Active; Enter confirms, Escape cancels and writes nothing | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-69 | K, L | Axe scan and raw-key check | The Set as Active and the Restore Defaults dialogs | [activate.spec.ts](../../web/e2e/tests/console/branding/activate.spec.ts) | ✅ |
| C-BRD-80 | H | A branding:read-only admin sees the grid but not New Template | The create and edit routes are refused | [access.spec.ts](../../web/e2e/tests/console/branding/access.spec.ts) | ✅ |
| C-BRD-81 | H | Permission denied for a lesser role | A branding:read-only admin is not offered Edit, Set as Active, Restore or Delete | [access.spec.ts](../../web/e2e/tests/console/branding/access.spec.ts) | ❌ [UIX-298](../planning/backlog/14-frontend/UIX-298-menus-headers-and-tabs-offer-actions-the-role-cannot-perform-flows-providers-branding-invites.md) |
| C-BRD-82 | H | Permission denied for a lesser role | Writes from a branding:read-only session are refused by the server (403), nothing changes | [access.spec.ts](../../web/e2e/tests/console/branding/access.spec.ts) | ✅ |
| C-BRD-83 | H | Activating is its own permission | Branding:update cannot activate, branding:activate can; neither can delete | [access.spec.ts](../../web/e2e/tests/console/branding/access.spec.ts) | ✅ |
| C-BRD-84 | H | A user with no branding permissions cannot read templates either | The route says so | [access.spec.ts](../../web/e2e/tests/console/branding/access.spec.ts) | ✅ |
| C-BRD-85 | K | Keyboard only and axe | Axe scan of the read-only grid | [access.spec.ts](../../web/e2e/tests/console/branding/access.spec.ts) | ❌ [UIX-302](../planning/backlog/14-frontend/UIX-302-flow-role-rows-and-branding-cards-nest-a-button-inside-a-button.md) |
| C-BRD-90 | I | Another tenant's template is not found in this console and is absent from the list | Every request answers 404 and nothing changes | [access.spec.ts](../../web/e2e/tests/console/branding/access.spec.ts) | ✅ |
| C-BRD-91 | I | The other tenant has its own system templates with the same names | This tenant's are untouched by its activations | [access.spec.ts](../../web/e2e/tests/console/branding/access.spec.ts) | ✅ |
| C-BRD-95 | E | Name uniqueness per tenant | Template names are not unique at all today (C-BRD-11, PLT-053), so there is no tenant scope to assert. | — | ➖ |
| C-BRD-96 | A | Pixel-level rendering of each login template and theme token | The editor's previews and the identity layouts are visual; the suite asserts what is saved and what the hosted login shows (C-BRD-62). | — | ➖ |

### Console › Email and SMS templates (`C-TPL`)

[Inventory](inventory.md#c13) · specs in [`web/e2e/tests/console/templates/`](../../web/e2e/tests/console/templates/) · 80 cases: 66 ✅, 14 ❌ on 6 tickets, 3 ➖ (run 2026-12-23, [report](reports/2026-12-23-c/summary.md)).

Scope: Email and SMS template edit form, the status actions, the listings and details pages, and the access rules around them. The templates are seeded per tenant: there is no create and no delete, so those flows do not exist to test.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-TPL-01 | A | happy path | every field saved as entered, the list shows the status | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-02 | A | the name is read-only and the edit keeps what was not touched | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-03 | D | a subject of 255 characters is saved (the server limit) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-04 | D | 255 emoji (four bytes each) are 255 characters | saved; 256 refused by the server with its own message | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-TPL-05 | B | required fields empty | one error each, summary, aria-invalid, no PUT | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-06 | C | the short field needs 3 characters; 2 is refused, 3 is accepted | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-07 | D | unicode and emoji are saved as typed (counted in characters, not bytes) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-08 | D | a whitespace-only body is refused on the form, nothing is sent | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [UIX-284](../planning/backlog/14-frontend/UIX-284-template-forms-accept-blank-content-and-an-unbounded-subject.md) |
| C-TPL-09 | D | the server saves a very large body and returns it unchanged | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-10 | A | one success toast per save (the hook and the page both announce it) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [UIX-285](../planning/backlog/14-frontend/UIX-285-saving-a-template-toasts-success-twice.md) |
| C-TPL-12 | F | double click Update Template sends exactly one PUT | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-13 | G | a 500 on save | the error is shown, the form keeps the edit and is usable again | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-14 | G | a real 400 from the server | its reason is shown, the form keeps the edit, nothing is saved | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-15 | G | an unknown template id shows the not-found state, no crash, no raw keys | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-16 | J | reload mid-edit asks first and drops the edit; Back asks Keep editing or Discard | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-17 | J | after saving, browser Back sends no second PUT and a clean Cancel leaves without a prompt | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [UIX-289](../planning/backlog/14-frontend/UIX-289-edit-form-reopened-by-back-after-a-save-is-dirty.md) |
| C-TPL-18 | K | keyboard only | Tab through the fields, change one, Enter on Update Template | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-19 | K | keyboard only | the status select opens, moves and chooses with the keys and keeps focus | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-20 | K, L | axe scan and raw-key scan | the form, with every error shown, and the discard dialog | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-21 | D | a subject of 256 characters is refused on the field before any request | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [UIX-284](../planning/backlog/14-frontend/UIX-284-template-forms-accept-blank-content-and-an-unbounded-subject.md) |
| C-TPL-22 | C | the server refuses a body that is not a valid template (an unclosed action would break every send) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [PLT-046](../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-TPL-23 | D | a whitespace-only subject is refused (it would send mail with a blank subject line) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [PLT-046](../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-TPL-31 | A | happy path | every field saved as entered, the list shows the status | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-32 | A | the name is read-only and the edit keeps what was not touched | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-35 | B | required fields empty | one error each, summary, aria-invalid, no PUT | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-36 | C | the short field needs 3 characters; 2 is refused, 3 is accepted | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-37 | D | unicode and emoji are saved as typed (counted in characters, not bytes) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-38 | D | a whitespace-only body is refused on the form, nothing is sent | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [UIX-284](../planning/backlog/14-frontend/UIX-284-template-forms-accept-blank-content-and-an-unbounded-subject.md) |
| C-TPL-39 | D | the server saves a very large body and returns it unchanged | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-40 | A | one success toast per save (the hook and the page both announce it) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [UIX-285](../planning/backlog/14-frontend/UIX-285-saving-a-template-toasts-success-twice.md) |
| C-TPL-42 | F | double click Update Template sends exactly one PUT | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-43 | G | a 500 on save | the error is shown, the form keeps the edit and is usable again | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-44 | G | a real 400 from the server | its reason is shown, the form keeps the edit, nothing is saved | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-45 | G | an unknown template id shows the not-found state, no crash, no raw keys | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-46 | J | reload mid-edit asks first and drops the edit; Back asks Keep editing or Discard | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-47 | J | after saving, browser Back sends no second PUT and a clean Cancel leaves without a prompt | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [UIX-289](../planning/backlog/14-frontend/UIX-289-edit-form-reopened-by-back-after-a-save-is-dirty.md) |
| C-TPL-48 | K | keyboard only | Tab through the fields, change one, Enter on Update Template | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-49 | K | keyboard only | the status select opens, moves and chooses with the keys and keeps focus | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-50 | K, L | axe scan and raw-key scan | the form, with every error shown, and the discard dialog | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-51 | C | the server refuses a message that is not a valid template ({{.OTP is stored today) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [PLT-046](../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-TPL-52 | D | the message field counts characters, not bytes, and the server keeps them all | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ✅ |
| C-TPL-53 | D | the server bounds an SMS message (a text over the carrier limit is refused, not stored) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/templates/form.spec.ts) | ❌ [PLT-046](../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-TPL-61 | A | row menu | Deactivate explains the effect, confirms, saves; then the header Activate restores it | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-62 | A | the row menu offers only the valid transition for each status | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-63 | F | double click the Deactivate confirm sends exactly one PATCH | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-64 | J | Cancel and Escape on the confirm dialog send nothing | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-65 | G | a 500 on the status change | the error is shown, no success toast, the badge is unchanged | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-66 | K | keyboard only | row menu, Deactivate Template, Enter on the confirm | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-67 | K, L | axe and raw-key scan of the confirm dialog and the toast | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-68 | H | the status API refuses an unknown status | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-81 | A | row menu | Deactivate explains the effect, confirms, saves; then the header Activate restores it | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-82 | A | the row menu offers only the valid transition for each status | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-83 | F | double click the Deactivate confirm sends exactly one PATCH | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-84 | J | Cancel and Escape on the confirm dialog send nothing | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-85 | G | a 500 on the status change | the error is shown, no success toast, the badge is unchanged | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-86 | K | keyboard only | row menu, Deactivate Template, Enter on the confirm | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-87 | K, L | axe and raw-key scan of the confirm dialog and the toast | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-88 | H | the status API refuses an unknown status | As the steps state; see the spec. | [status.spec.ts](../../web/e2e/tests/console/templates/status.spec.ts) | ✅ |
| C-TPL-101 | A | search finds a template by name and by subject; a miss shows the empty state | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-102 | A | the status filter narrows the list and survives a reload | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-103 | J | a row opens the details page; browser Back returns to the same searched list | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-104 | A | the details page shows what was saved and the Preview tab renders the HTML | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-105 | A | View Details and Edit Template from the row menu, and Edit from the header, reach the right pages | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-106 | K | keyboard only | Tab from search reaches the row menu; Enter opens it | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-107 | K, L | axe and raw-key scan | the listing, the row menu, the details page with both tabs, the header menu | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-108 | I | an id that belongs to no tenant answers 404 on read, update and status, and the pages show not found | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-120 | H | a email-template:read-only admin sees the list and details but no Edit or status action; /edit is refused | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ❌ [UIX-290](../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-TPL-121 | H | the same admin's browser is answered 403 to a save and a status change; nothing changes | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-122 | H | a user with no template permission cannot read the list or a template | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-131 | A | search finds a template by name; a miss shows the empty state | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-132 | A | the status filter narrows the list and survives a reload | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-133 | J | a row opens the details page; browser Back returns to the same searched list | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-134 | A | the details page shows what was saved and counts the characters | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-135 | A | View Details and Edit Template from the row menu, and Edit from the header, reach the right pages | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-136 | K | keyboard only | Tab from search reaches the row menu; Enter opens it | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-137 | K, L | axe and raw-key scan | the listing, the row menu, the details page, the header menu | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-138 | I | an id that belongs to no tenant answers 404 on read, update and status, and the pages show not found | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-150 | H | a sms-template:read-only admin sees the list and details but no Edit or status action; /edit is refused | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ❌ [UIX-290](../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-TPL-151 | H | the same admin's browser is answered 403 to a save and a status change; nothing changes | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-152 | H | a user with no template permission cannot read the list or a template | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/templates/access.spec.ts) | ✅ |
| C-TPL-190 | E | Duplicate of a unique field | There is no create, and the name is read-only: no unique field can be duplicated. | — | ➖ |
| C-TPL-191 | A | Create and delete a template | No such flow exists in the console or the API: templates are seeded per tenant. | — | ➖ |
| C-TPL-192 | I | Another tenant's template id | A foreign tenant's template id cannot be obtained through any API a test may call (no cross-tenant mirror for templates), so isolation is checked with an id no tenant owns (C-TPL-108, C-TPL-138): 404 on read, update and status. The tenant scoping itself is covered by the Go tests (`TEN-011`). | — | ➖ |

### Console › Security settings (`C-SEC`)

[Inventory](inventory.md#c14) · specs in [`web/e2e/tests/console/security/`](../../web/e2e/tests/console/security/) · 138 cases: 109 ✅, 29 ❌ on 8 tickets, 4 ➖ (run 2026-12-23, [report](reports/2026-12-23-c/summary.md)).

Scope: The seven configure pages (password, MFA, lockout, sessions, tokens, registration, threat), the IP restriction rules (dialog and actions), the Signing Keys tab, the server rules the forms do not check, and the access rules around them.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-SEC-20 | D | a value that cannot be stored (2147483648) is refused on Temporary Password Validity (hours) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-21 | A | happy path | change Temporary Password Validity (hours), saved, shown on the view tab, nothing else changes | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-22 | B | a cleared number field is refused with its own message | summary, aria-invalid, no PUT | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-23 | C, D | every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-24 | F | double click Save Changes sends exactly one PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-25 | G | a 500 on save | the message is shown, the form keeps the edit and is usable, nothing claims success | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-26 | J | reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-27 | K | keyboard only | reach the field with Tab, type, Enter saves | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-28 | K, L | axe and raw-key scan | the view tab, the form, the form after a refusal, the discard dialog | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-29 | D | the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-30 | D | a value that cannot be stored (2147483648) is refused on Trusted Device (days) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-31 | A | happy path | change Trusted Device (days), saved, shown on the view tab, nothing else changes | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-32 | B | a cleared number field is refused with its own message | summary, aria-invalid, no PUT | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-33 | C, D | every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-34 | F | double click Save Changes sends exactly one PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-35 | G | a 500 on save | the message is shown, the form keeps the edit and is usable, nothing claims success | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-36 | J | reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-37 | K | keyboard only | reach the field with Tab, type, Enter saves | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-38 | K, L | axe and raw-key scan | the view tab, the form, the form after a refusal, the discard dialog | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-39 | D | the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-40 | D | a value that cannot be stored (2147483648) is refused on Progression Reset (hours) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [PLT-052](../planning/backlog/07-platform-infra/PLT-052-security-settings-without-a-maximum-accept-any-number.md) |
| C-SEC-41 | A | happy path | change Progression Reset (hours), saved, shown on the view tab, nothing else changes | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-42 | B | a cleared number field is refused with its own message | summary, aria-invalid, no PUT | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-43 | C, D | every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-44 | F | double click Save Changes sends exactly one PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-45 | G | a 500 on save | the message is shown, the form keeps the edit and is usable, nothing claims success | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-46 | J | reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-47 | K | keyboard only | reach the field with Tab, type, Enter saves | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-48 | K, L | axe and raw-key scan | the view tab, the form, the form after a refusal, the discard dialog | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-49 | D | the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-50 | D | a value that cannot be stored (2147483648) is refused on Reuse Grace (seconds) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [PLT-052](../planning/backlog/07-platform-infra/PLT-052-security-settings-without-a-maximum-accept-any-number.md) |
| C-SEC-51 | A | happy path | change Reuse Grace (seconds), saved, shown on the view tab, nothing else changes | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-52 | B | a cleared number field is refused with its own message | summary, aria-invalid, no PUT | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-53 | C, D | every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-54 | F | double click Save Changes sends exactly one PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-55 | G | a 500 on save | the message is shown, the form keeps the edit and is usable, nothing claims success | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-56 | J | reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-57 | K | keyboard only | reach the field with Tab, type, Enter saves | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-58 | K, L | axe and raw-key scan | the view tab, the form, the form after a refusal, the discard dialog | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-59 | D | the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-60 | D | a value that cannot be stored (2147483648) is refused on Clock Skew Leeway (seconds) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-61 | A | happy path | change Clock Skew Leeway (seconds), saved, shown on the view tab, nothing else changes | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-62 | B | a cleared number field is refused with its own message | summary, aria-invalid, no PUT | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-63 | C, D | every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-64 | F | double click Save Changes sends exactly one PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-65 | G | a 500 on save | the message is shown, the form keeps the edit and is usable, nothing claims success | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-66 | J | reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-67 | K | keyboard only | reach the field with Tab, type, Enter saves | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-68 | K, L | axe and raw-key scan | the view tab, the form, the form after a refusal, the discard dialog | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-69 | D | the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-70 | D | a value that cannot be stored (2147483648) is refused on Verification Token TTL (hours) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [PLT-052](../planning/backlog/07-platform-infra/PLT-052-security-settings-without-a-maximum-accept-any-number.md) |
| C-SEC-71 | A | happy path | change Verification Token TTL (hours), saved, shown on the view tab, nothing else changes | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-72 | B | a cleared number field is refused with its own message | summary, aria-invalid, no PUT | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-73 | C, D | every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-74 | F | double click Save Changes sends exactly one PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-75 | G | a 500 on save | the message is shown, the form keeps the edit and is usable, nothing claims success | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-76 | J | reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-77 | K | keyboard only | reach the field with Tab, type, Enter saves | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-78 | K, L | axe and raw-key scan | the view tab, the form, the form after a refusal, the discard dialog | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-79 | D | the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-80 | D | a value that cannot be stored (2147483648) is refused on Distinct Accounts Limit (accounts/IP/hour) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [PLT-052](../planning/backlog/07-platform-infra/PLT-052-security-settings-without-a-maximum-accept-any-number.md) |
| C-SEC-81 | A | happy path | change Distinct Accounts Limit (accounts/IP/hour), saved, shown on the view tab, nothing else changes | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-82 | B | a cleared number field is refused with its own message | summary, aria-invalid, no PUT | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-83 | C, D | every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ❌ [UIX-294](../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-84 | F | double click Save Changes sends exactly one PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-85 | G | a 500 on save | the message is shown, the form keeps the edit and is usable, nothing claims success | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-86 | J | reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-87 | K | keyboard only | reach the field with Tab, type, Enter saves | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-88 | K, L | axe and raw-key scan | the view tab, the form, the form after a refusal, the discard dialog | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-89 | D | the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | As the steps state; see the spec. | [settings.spec.ts](../../web/e2e/tests/console/security/settings.spec.ts) | ✅ |
| C-SEC-101 | D | the server refuses Trusted Device above 365 days, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-102 | D | the server refuses Enrollment Grace above 90 days, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-103 | D | the server refuses Admin Grace above 90 days, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-104 | D | the server refuses Recovery Codes between 1 and 7, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-105 | D | the server refuses SMS as a method while Allow SMS is off, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-106 | D | the server refuses a preferred method that is not allowed, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-107 | D | the server refuses SameSite None without Secure cookies, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-108 | D | the server refuses Max Lockout Duration shorter than Lockout Duration, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-109 | D | the server refuses Auto-Confirm together with Require Email Verification, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-110 | D | the server refuses a domain in both the allowed and the blocked list, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-111 | D | the server refuses an email domain that is not a domain, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-112 | D | the server refuses Step-Up Threshold above Block Threshold, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-113 | D | the server refuses IP Reputation Check turned on (no provider is configured), and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-114 | D | the server refuses Block Tor Exit Nodes turned on (no provider is configured), and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-115 | D | the server refuses an unknown token claim, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-116 | D | the server refuses an unknown signing algorithm, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-117 | D | the server refuses Minimum Length above Maximum Length, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-118 | D | the server refuses an unknown hashing algorithm, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-119 | D | the server refuses an unknown mode, and the row is unchanged | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-130 | G | a real 400 (Max Lockout Duration below Lockout Duration) | the reason is shown, the form keeps the values and is usable | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-131 | G | the 400 is shown on the field it names, not only as a toast | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-132 | A | a save is a partial patch | a field left out of a PUT keeps its value; a field the setting does not have is refused | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-133 | A | every setting is readable and complete before anything is saved (defaults are served) | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-151 | C | the form refuses Trusted Device above 365 days on the field before any request | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ❌ [UIX-288](../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-152 | C | the form refuses Enrollment Grace above 90 days on the field before any request | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ❌ [UIX-288](../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-153 | C | the form refuses Admin Grace above 90 days on the field before any request | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ❌ [UIX-288](../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-158 | C | the form refuses Max Lockout Duration shorter than Lockout Duration on the field before any request | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ❌ [UIX-288](../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-162 | C | the form refuses Step-Up Threshold above Block Threshold on the field before any request | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ❌ [UIX-288](../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-167 | C | the form refuses Minimum Length above Maximum Length on the field before any request | As the steps state; see the spec. | [rules.spec.ts](../../web/e2e/tests/console/security/rules.spec.ts) | ✅ |
| C-SEC-170 | A | a lower Max Failed Attempts locks the account on the hosted login after that many wrong passwords | As the steps state; see the spec. | [enforcement.spec.ts](../../web/e2e/tests/console/security/enforcement.spec.ts) | ✅ |
| C-SEC-171 | A | Require Number makes the server refuse a password without a digit, and accept one with a digit | As the steps state; see the spec. | [enforcement.spec.ts](../../web/e2e/tests/console/security/enforcement.spec.ts) | ✅ |
| C-SEC-172 | A | dropping the roles claim in the Token settings removes it from the next access token (tenant_id is always stamped) | As the steps state; see the spec. | [enforcement.spec.ts](../../web/e2e/tests/console/security/enforcement.spec.ts) | ✅ |
| C-SEC-173 | A | every additional claim can be removed | saving an empty list stores an empty list | [enforcement.spec.ts](../../web/e2e/tests/console/security/enforcement.spec.ts) | ❌ [PLT-051](../planning/backlog/07-platform-infra/PLT-051-token-settings-cannot-be-saved-with-no-additional-claims.md) |
| C-SEC-200 | A | happy path | a Deny rule from the dialog is listed and returned by the API as entered | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-201 | A | addresses of every shape are accepted and returned | IPv4, IPv4 CIDR, IPv6, IPv6 CIDR | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-202 | B | an empty dialog | IP address and Description are required; no POST | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-203 | C | addresses that are not IPs or CIDR ranges are refused with the format message; valid shapes are not | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-204 | D | a description of 255 characters is saved as typed | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-205 | D | the server refuses an over-long description and a whitespace-only one (crafted requests) | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ❌ [PLT-046](../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-SEC-206 | E | there is no uniqueness rule | a second rule for the same address is created by the form and by the API alike | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-207 | F | double click Add Rule sends exactly one POST; one rule exists | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ❌ [UIX-291](../planning/backlog/14-frontend/UIX-291-more-controls-send-a-second-request-on-a-double-click.md) |
| C-SEC-208 | G | a 500 on create | the message is shown, the dialog stays open with its values, nothing claims success | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-209 | J | Cancel and Escape close the dialog without a request; reopening it is empty | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-210 | K | keyboard only | open the dialog with Enter, fill, choose the type with the keys, Enter submits; focus returns to the opener | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-211 | K, L | axe and raw-key scan | the empty tab, the list, the add dialog with errors | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-212 | D | a description of 200 accented letters (400 bytes, 200 characters) is saved as typed | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-220 | A | Edit Rule | change the address, description and status; saved as entered | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-221 | A | Deactivate Rule explains it is no longer enforced, then Activate Rule enforces it again | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-222 | A | a Deny rule is enforced on the sign-in route | requests from its range are refused; deactivating the rule lifts the refusal | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-223 | A | Delete Rule | the button waits for the exact address; the rule is gone | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-224 | F | double click the Deactivate confirm and the Delete confirm send one request each | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-225 | F | double click Update sends exactly one PUT | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ❌ [UIX-291](../planning/backlog/14-frontend/UIX-291-more-controls-send-a-second-request-on-a-double-click.md) |
| C-SEC-226 | G | a 500 on the status change and on delete | shown, no success toast, the rule is kept | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-227 | J | Cancel on a confirm dialog sends nothing; K and L axe and raw-key scan of the confirm and delete dialogs | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-228 | A | the search box finds a rule by its address and by its description, the status filter narrows the list, and both survive a reload | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ❌ [PLT-050](../planning/backlog/07-platform-infra/PLT-050-ip-rules-list-answers-500-when-filtered-by-address.md) |
| C-SEC-229 | I | an id that belongs to no tenant answers 404 on read, update, status and delete | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-230 | A | the status filter of the rules tab narrows the list and survives a reload | As the steps state; see the spec. | [ip-rules.spec.ts](../../web/e2e/tests/console/security/ip-rules.spec.ts) | ✅ |
| C-SEC-300 | J | the selected tab is part of the URL and survives a reload; the default is Password Policy; an unknown tab falls back | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ✅ |
| C-SEC-301 | A | every view tab shows the stored values | what the API holds is what the tab says | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ✅ |
| C-SEC-302 | K | keyboard only | the arrow keys move between the tabs, Tab reaches Configure, Enter opens the form | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ✅ |
| C-SEC-303 | A | Configure on each tab opens its own form | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ✅ |
| C-SEC-304 | A | the Signing Keys tab lists the active key; Mark compromised asks first and Cancel sends nothing | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ✅ |
| C-SEC-305 | K, L | axe and raw-key scan of the Signing Keys tab | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ✅ |
| C-SEC-310 | H | a security-setting:read-only admin sees every settings tab but no Configure button; the configure routes are refused | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ❌ [UIX-290](../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-SEC-311 | H | the same admin's browser reads every setting and is answered 403 to every save; nothing changes | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ✅ |
| C-SEC-312 | H | an admin with no security permission gets "You don't have access" on /security and 403 from every setting | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ✅ |
| C-SEC-313 | H | an ip-restriction-rule:read-only admin sees the rules but no Add IP Rule or row actions; the browser is answered 403 to create, update, status and delete | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ❌ [UIX-290](../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-SEC-314 | H | a lesser admin cannot rotate, retire or compromise a signing key | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/security/access.spec.ts) | ✅ |
| C-SEC-390 | E | Duplicate of a unique field, security settings | The seven settings are single rows per tenant. (IP rules: C-SEC-206.) | — | ➖ |
| C-SEC-391 | I | Another tenant's setting | No route carries an id and no other tenant's admin can be signed in from the suite. IP rule ids: C-SEC-229 (an id no tenant owns). Covered by the Go tests (`TST-013`). | — | ➖ |
| C-SEC-392 | A | Rotate key, Retire, Mark compromised: execute | Not run. Rotating or retiring a signing key stops every other spec's tokens from verifying on the shared stack (TOK-021). The dialogs, their Cancel, and the 403 for a lesser role are tested (C-SEC-304, C-SEC-314). | — | ➖ |
| C-SEC-393 | A | MFA mode, sessions, registration and threat settings change behaviour in the identity app | Not run: their effect is tenant-wide and would sign out, lock out or block the specs running beside them. Password, lockout and token settings are enforced end to end (C-SEC-170…172). | — | ➖ |

### Console › Webhooks (`C-WHK`)

[Inventory](inventory.md#c15) · specs in [`web/e2e/tests/console/webhooks/`](../../web/e2e/tests/console/webhooks/) · 70 cases: 57 ✅, 13 ❌ on 8 tickets, 2 ➖ (run 2026-12-23, [report](reports/2026-12-23-c/summary.md)).

Scope: The webhook create and edit form with its one-time signing secret, the status and delete actions, the event subscriptions, the deliveries tab and replay, the listing, and the access rules around them.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-WHK-01 | A | happy path | every field saved as entered; the one-time secret page; the API returns the endpoint | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-02 | A | the signing secret is shown once | not in the API, the details page, the list or the page after leaving | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-03 | A | the secret page copies the secret to the clipboard and says so | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-04 | B | required fields empty | one message each, the summary counts them, aria-invalid, no POST | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-05 | C | format rules | not a URL, retries and timeout out of range or fractional, description too long; no POST | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-06 | C | a plain http:// URL is refused by the form before any request (the server only accepts https) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ❌ [UIX-287](../planning/backlog/14-frontend/UIX-287-webhook-form-accepts-http-urls.md) |
| C-WHK-07 | C | the server refuses http:// and internal addresses | its reason is shown on the URL field, nothing is created | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-08 | D | retries 10 and timeout 120 (the upper limits) are accepted by the form and saved by the server | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-09 | D | the server enforces the same limits as the form (crafted requests) | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ❌ [PLT-048](../planning/backlog/07-platform-infra/PLT-048-webhook-create-mishandles-values-at-its-limits.md) |
| C-WHK-10 | D | a URL of 2048 characters is saved; 2049 is refused by the form | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-11 | D | a description of 500 characters is saved; 501 is refused | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-12 | D | 400 emoji are 400 characters | the form accepts them (it counts UTF-16 units, so it refuses past 250) | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-WHK-13 | D | leading and trailing spaces around the URL are not stored | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-14 | E | two endpoints may share a URL when the server accepts it; the answer is the same on the form and the API | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-15 | F | double click Create Webhook sends exactly one POST; one endpoint exists | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-16 | G | a 500 on create | the message is shown, the form keeps its values and is usable, no secret page | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-17 | J | reload mid-form asks first, nothing is created; Cancel and Back ask Keep editing or Discard; Back after the secret page sends no POST | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-18 | K | keyboard only | fill the form with the keys, Enter submits, Tab to the continue button, Enter opens the details | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-19 | K, L | axe and raw-key scan | the empty form, with every error, and the secret page | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-20 | D | Max retries 0 (never retry) is saved as 0, and a timeout of 1 second as 1 | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ❌ [PLT-048](../planning/backlog/07-platform-infra/PLT-048-webhook-create-mishandles-values-at-its-limits.md) |
| C-WHK-21 | D | a description of 500 Japanese characters (1500 bytes) is saved as typed | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-WHK-22 | D | the server refuses a URL longer than the form allows (2049 characters) with a 400 | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ❌ [PLT-048](../planning/backlog/07-platform-infra/PLT-048-webhook-create-mishandles-values-at-its-limits.md) |
| C-WHK-30 | A | happy path | change every field; no secret page without a rotation; the API shows the edit | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-31 | A | Rotate signing secret | a new secret is shown once and the old one is not returned again | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ❌ [PLT-049](../planning/backlog/07-platform-infra/PLT-049-webhook-secret-rotation-returns-no-new-secret.md) |
| C-WHK-32 | B | edit | empty URL, retries and timeout show their messages; no PUT | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-33 | C, D | edit | 11 retries, 121 seconds and a 501-character description are refused; boundary values are saved | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-34 | E | editing onto another endpoint's URL gives the same answer as creating one | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-35 | F | double click Update Webhook sends exactly one PUT | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-36 | F | double click Update with Rotate signing secret rotates once | one PUT, one secret | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ❌ [PLT-049](../planning/backlog/07-platform-infra/PLT-049-webhook-secret-rotation-returns-no-new-secret.md) |
| C-WHK-37 | G | a 500 on update | shown, the edit stays in the form; a refused rotation shows no secret page | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-38 | G | an unknown webhook id shows the not-found state on the details and edit pages | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-39 | J | Back with an unsaved edit asks first; saving, then reloading shows the saved value; a clean Cancel leaves | As the steps state; see the spec. | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-40 | J | a rotation that is turned on and never saved is a dirty form | Back asks first | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-41 | K | keyboard only | type in the description, Space toggles the rotation switch, Enter in a number field saves | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-42 | K, L | axe and raw-key scan | the edit form and the discard dialog | [form.spec.ts](../../web/e2e/tests/console/webhooks/form.spec.ts) | ✅ |
| C-WHK-50 | A | row menu Deactivate explains the effect, confirms, saves; the header Activate brings it back | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-51 | A | the row menu offers only the valid transition for each status | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-52 | F | double click the Deactivate confirm sends exactly one PATCH | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-53 | J | Cancel and Escape on the confirm dialog send nothing | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-54 | G | a 500 on the status change | the error is shown, no success toast, the badge is unchanged | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-55 | K | keyboard only | row menu, Deactivate Webhook, Enter on the confirm | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-56 | K, L | axe and raw-key scan of the confirm dialog and the toast | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-60 | A | Delete | the button waits for the exact URL; the endpoint is gone from the API and the list | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-61 | A | Delete from the row menu | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-62 | F | double click Delete sends exactly one DELETE | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-63 | J | typing the URL and pressing Cancel sends no DELETE | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-64 | G | a 500 on DELETE | the error is shown, still on the details page, the endpoint is kept | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-65 | K | keyboard only | type the URL, Tab to Delete, Enter; K and L axe and raw-key scan of the dialog | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-66 | I | an id that belongs to no tenant answers 404 on read, update, status, delete, subscriptions and deliveries | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-70 | A | the Events tab subscribes and unsubscribes one event type; the API lists it | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-71 | F | double click a subscribe switch sends exactly one POST | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ❌ [UIX-291](../planning/backlog/14-frontend/UIX-291-more-controls-send-a-second-request-on-a-double-click.md) |
| C-WHK-72 | G | a 500 on subscribe | "Failed to subscribe", the switch goes back off | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-73 | J | the selected tab is part of the URL and survives a reload; Back leaves the tab | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-74 | A | a new endpoint has no deliveries | the empty state, Refresh sends one GET | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-75 | A | a delivery row shows its event, status, response and attempt; Replay posts the event and the endpoint | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ❌ [UIX-292](../planning/backlog/14-frontend/UIX-292-replay-on-one-endpoint-replays-to-every-active-endpoint.md) |
| C-WHK-76 | G | a replay the server refuses (an event it does not know) | "Replay failed" with the reason, no success toast | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ❌ [UIX-292](../planning/backlog/14-frontend/UIX-292-replay-on-one-endpoint-replays-to-every-active-endpoint.md) |
| C-WHK-77 | F | double click Replay sends exactly one POST | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-78 | K, L | axe and raw-key scan | the details page on the Overview and Deliveries tabs, and the header menu | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ✅ |
| C-WHK-79 | K | the Events tab passes the axe scan (colour contrast of the event rows) | As the steps state; see the spec. | [actions.spec.ts](../../web/e2e/tests/console/webhooks/actions.spec.ts) | ❌ [UIX-293](../planning/backlog/14-frontend/UIX-293-webhook-events-tab-fails-colour-contrast.md) |
| C-WHK-100 | A | search finds an endpoint by URL; a miss shows the empty state with no raw keys | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-101 | A | the status filter narrows the list and survives a reload | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-102 | J | a row opens the details page; Back returns to the same searched list | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-103 | A | View Details and Edit Webhook from the row menu, and Edit from the header, reach the right pages | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-104 | A | the details page shows the endpoint's settings and says the secret is not retrievable | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-105 | K | keyboard only | Tab from search reaches New Webhook, Enter opens /webhooks/create | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-106 | K, L | axe and raw-key scan | the listing and the row menu | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-110 | H | a webhook-endpoint:read-only admin sees the list and details but no New Webhook, Edit, status, Delete, event switch or Replay; create and edit are refused | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ❌ [UIX-290](../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-WHK-111 | H | the same admin's browser reads the endpoint without its secret and is answered 403 to create, update, status, delete, subscribe and replay; nothing changes | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-112 | H | an admin with no webhook permission gets "You don't have access" on the list and 403 from the API | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-113 | H | a webhook-endpoint:create-only admin cannot read back what they created (create does not imply read) | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/webhooks/access.spec.ts) | ✅ |
| C-WHK-190 | I | Another tenant's webhook id | A foreign tenant's endpoint id cannot be obtained through any API a test may call (no cross-tenant mirror, no other tenant admin), so isolation is checked with an id no tenant owns (C-WHK-66). The tenant scoping is covered by `handler_endpoint_tenant_test.go`. | — | ➖ |
| C-WHK-191 | A | A delivery that really reaches an endpoint, then Replay | Not run end to end: deliveries are made asynchronously to a public HTTPS URL, which the suite cannot reach. The list is answered with a delivery row of the documented shape and the replay request is observed (C-WHK-75…77). | — | ➖ |

### Console › Events and event routes (`C-EVT`)

[Inventory](inventory.md#c16) · specs in [`web/e2e/tests/console/events/`](../../web/e2e/tests/console/events/) · 41 cases: 33 ✅, 8 ❌ on 6 tickets, 2 ➖ (run 2026-12-23, [report](reports/2026-12-23-d/summary.md)).

Scope: event routes (create, edit, enable, disable, delete), the route listing, the event type catalog and its tenant-wide switch, and the access rules around them. The second tenant cannot be given an administrator through the public API (a member added to it is a credential-less copy, and the root's cross-tenant routes refuse elevated roles), so case I uses ids that are not the tenant's. Every case owns one event type of the catalog (slots in `events.ts`) so the cases run in parallel.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-EVT-01 | A | create a route from the form | toast, back on the list, the API holds an enabled RabbitMQ route | [routes.spec.ts](../../web/e2e/tests/console/events/routes.spec.ts) | ✅ |
| C-EVT-02 | A | edit a route | the type is read-only, the Enabled switch saves; from the row menu and by clicking the row | [routes.spec.ts](../../web/e2e/tests/console/events/routes.spec.ts) | ✅ |
| C-EVT-03 | A | disable asks first and says what stops | enable asks nothing; both are saved and toasted | [routes.spec.ts](../../web/e2e/tests/console/events/routes.spec.ts) | ✅ |
| C-EVT-04 | A | delete types the key to confirm | toast, gone from the list and the API, and the type can be routed again | [routes.spec.ts](../../web/e2e/tests/console/events/routes.spec.ts) | ✅ |
| C-EVT-05 | A, J | the create form offers only event types without a route | the list searches by key and filters by status; both survive a reload | [routes.spec.ts](../../web/e2e/tests/console/events/routes.spec.ts) | ✅ |
| C-EVT-06 | A, J | the tab is in the URL | Event Routes and Event Types survive a reload; Webhooks is the first tab | [routes.spec.ts](../../web/e2e/tests/console/events/routes.spec.ts) | ✅ |
| C-EVT-07 | B | empty form | the event type is required, on the field, aria-invalid, and no POST | [routes.spec.ts](../../web/e2e/tests/console/events/routes.spec.ts) | ✅ |
| C-EVT-08 | C | the server refuses a non-UUID, an unknown and a missing event type, and a bad route id | as the title says | [routes.spec.ts](../../web/e2e/tests/console/events/routes.spec.ts) | ✅ |
| C-EVT-09 | E, G | a second route for an event type is refused with 409, and the form shows it on the Event type field | as the title says | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ❌ [UIX-271](../planning/backlog/14-frontend/UIX-271-event-route-duplicate-409-is-a-toast-only.md) |
| C-EVT-10 | F | double click Create Route and Update Route | one POST, one PUT | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ✅ |
| C-EVT-11 | F | double click the Disable confirm and the Delete confirm | one PUT, one DELETE | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ✅ |
| C-EVT-12 | G, L | create answered with 500 | the error is shown, the choice is kept, the button works again, nothing is created | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ✅ |
| C-EVT-13 | G | update, disable, enable and delete answered with 500 | shown, nothing claims success, the route is as it was | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ✅ |
| C-EVT-14 | G | a real 404 | the route was deleted elsewhere, the console says so and claims no success | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ✅ |
| C-EVT-15 | G, L | the list and the catalog fail to load (500) | an error state, not a blank page; an unknown route id says so | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ✅ |
| C-EVT-16 | J | Cancel on a dirty create form asks first | Keep editing keeps the choice, Discard leaves with no POST | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ✅ |
| C-EVT-17 | J | reload mid-form asks first and then shows an empty form | the browser Back after a create sends nothing | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ✅ |
| C-EVT-18 | J | an edit left half-way prompts | after Update and a reload the form shows the saved value | [errors.spec.ts](../../web/e2e/tests/console/events/errors.spec.ts) | ✅ |
| C-EVT-19 | A, C | an update that does not say whether to enable or disable is refused, not read as "enable" | as the title says | [routes.spec.ts](../../web/e2e/tests/console/events/routes.spec.ts) | ❌ [PLT-045](../planning/backlog/07-platform-infra/PLT-045-event-route-update-without-enabled-turns-the-route-on.md) |
| C-EVT-20 | H | an event-route:read admin sees Event Routes and Event Types, not Webhooks, New Route, a row menu or the form routes | as the title says | [access.spec.ts](../../web/e2e/tests/console/events/access.spec.ts) | ✅ |
| C-EVT-21 | H | the same admin is not offered the event type switches, which need webhook-endpoint:update | as the title says | [access.spec.ts](../../web/e2e/tests/console/events/access.spec.ts) | ❌ [UIX-272](../planning/backlog/14-frontend/UIX-272-event-type-switches-offered-without-webhook-endpoint-update.md) |
| C-EVT-22 | H | the same admin's browser sends create, update, delete and the event type toggle | every write is 403 and nothing changes | [access.spec.ts](../../web/e2e/tests/console/events/access.spec.ts) | ✅ |
| C-EVT-23 | H | a webhook-endpoint:read admin sees Webhooks and Event Types, and the routes tab and API are closed to them | as the title says | [access.spec.ts](../../web/e2e/tests/console/events/access.spec.ts) | ✅ |
| C-EVT-24 | H | an admin with no event permission gets "You don't have access" on /events and 403 on every event API | as the title says | [access.spec.ts](../../web/e2e/tests/console/events/access.spec.ts) | ✅ |
| C-EVT-25 | H | an admin who may write but has no step-up (password only) is refused create, update, delete and the toggle | as the title says | [access.spec.ts](../../web/e2e/tests/console/events/access.spec.ts) | ✅ |
| C-EVT-26 | I | ids that are not this tenant's (another tenant's, unknown) answer 404 on read, update and delete, and create refuses them | as the title says | [access.spec.ts](../../web/e2e/tests/console/events/access.spec.ts) | ✅ |
| C-EVT-27 | D | — | — | — | ➖ the forms have no free-text field (one select and one switch); the search boxes are covered by C-EVT-05 and C-EVT-31 |
| C-EVT-28 | F | — | — | — | ➖ the event type switch flips on each click, so two clicks are two intended writes; the buttons that submit are in C-EVT-10 and C-EVT-11 |
| C-EVT-30 | A | the switch turns a type off for the tenant and on again | toast, the API override, the dimmed row | [types.spec.ts](../../web/e2e/tests/console/events/types.spec.ts) | ❌ [PLT-042](../planning/backlog/07-platform-infra/PLT-042-first-switch-off-of-an-event-type-is-stored-as-enabled.md) |
| C-EVT-31 | A | the catalog is grouped by category with counts | search matches key, category and description; a miss says so | [types.spec.ts](../../web/e2e/tests/console/events/types.spec.ts) | ✅ |
| C-EVT-32 | C | the toggle API refuses a missing or malformed event type id, and an unknown one is a 404 | as the title says | [types.spec.ts](../../web/e2e/tests/console/events/types.spec.ts) | ✅ |
| C-EVT-33 | G, L | the toggle answered with 500 | shown, the switch stays where the server has it, nothing is saved | [types.spec.ts](../../web/e2e/tests/console/events/types.spec.ts) | ✅ |
| C-EVT-34 | H | the Event Types tab of an event-route:read admin shows a type the tenant switched off as off | as the title says | [types.spec.ts](../../web/e2e/tests/console/events/types.spec.ts) | ❌ [UIX-272](../planning/backlog/14-frontend/UIX-272-event-type-switches-offered-without-webhook-endpoint-update.md) |
| C-EVT-35 | K, L | keyboard | Tab to a switch, Space flips it; the focus stays on it. axe and raw keys on the tab | [types.spec.ts](../../web/e2e/tests/console/events/types.spec.ts) | ✅ |
| C-EVT-36 | A | the catalog API is the same for the browser as for the operator and lists every category | as the title says | [types.spec.ts](../../web/e2e/tests/console/events/types.spec.ts) | ✅ |
| C-EVT-37 | A | the API stores the first switch-off of an event type as disabled, and answers what it stored | as the title says | [types.spec.ts](../../web/e2e/tests/console/events/types.spec.ts) | ❌ [PLT-042](../planning/backlog/07-platform-infra/PLT-042-first-switch-off-of-an-event-type-is-stored-as-enabled.md) |
| C-EVT-38 | K | a switched-off event type is still readable | the dimmed row meets the contrast threshold | [types.spec.ts](../../web/e2e/tests/console/events/types.spec.ts) | ❌ [UIX-283](../planning/backlog/14-frontend/UIX-283-disabled-event-type-row-fails-contrast.md) |
| C-EVT-40 | K | keyboard only | New Route, pick the type with the arrow keys, Tab to Create Route, Enter | [a11y.spec.ts](../../web/e2e/tests/console/events/a11y.spec.ts) | ✅ |
| C-EVT-41 | K | keyboard only | row menu → Edit Route, Space on the switch, Tab to Update Route, Enter | [a11y.spec.ts](../../web/e2e/tests/console/events/a11y.spec.ts) | ✅ |
| C-EVT-42 | K | keyboard only | Disable confirmed with Enter, then Delete with the key typed and Enter; focus returns to the page after each dialog | [a11y.spec.ts](../../web/e2e/tests/console/events/a11y.spec.ts) | ✅ |
| C-EVT-43 | K, L | axe and raw keys | the list, the empty and the filtered list, both forms with errors, every dialog and the toast | [a11y.spec.ts](../../web/e2e/tests/console/events/a11y.spec.ts) | ✅ |
| C-EVT-44 | K, L | axe and raw keys | the tab bar and the event types tab | [a11y.spec.ts](../../web/e2e/tests/console/events/a11y.spec.ts) | ✅ |
| C-EVT-45 | K | axe | the open event type list of the create form | [a11y.spec.ts](../../web/e2e/tests/console/events/a11y.spec.ts) | ❌ [UIX-273](../planning/backlog/14-frontend/UIX-273-open-select-list-fails-axe-scrollable-region.md) |

### Console › Audit logs (`C-AUD`)

[Inventory](inventory.md#c17) · specs in [`web/e2e/tests/console/audit-logs/`](../../web/e2e/tests/console/audit-logs/) · 27 cases: 21 ✅, 6 ❌ on 5 tickets, 5 ➖ (run 2026-12-23, [report](reports/2026-12-23-d/summary.md)).

Scope: the Audit Log tab, the entry details, and what administrator actions leave in the log (actor, action, outcome, address, before and after). Read-only area: B to F are ➖. The log has no date filter, so C-AUD-10 pins that fact.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-AUD-01 | A, J | the list shows action, outcome, actor, resource id, address and time, newest first | a row opens its details and Back returns | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-02 | A, L | the details page shows what the API holds | action, actor, resource, outcome, address, time and the changes | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-03 | A, J | the Resource and Outcome filters narrow the list | they are in the URL, survive a reload and clear | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-04 | A | the filters send the server what the log holds | every outcome and resource type of the API list matches | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-05 | A | the search box finds entries by their action or resource type | as the title says | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ❌ [UIX-275](../planning/backlog/14-frontend/UIX-275-audit-and-sign-in-log-search-require-every-field-to-match.md) |
| C-AUD-06 | A, J | paging | 10 rows a page, next, previous, first, last and the page size; the counts match the API | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-07 | A | the API pages, clamps and omits the total on request | limit above 100 is cut to 100, a page past the end is empty, include_total=false drops the count | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-08 | A | sorting | a column header sorts the list, ascending then descending, in the URL and in the API | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-09 | A | the Resource filter offers every resource type the log holds | as the title says | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ❌ [UIX-274](../planning/backlog/14-frontend/UIX-274-audit-resource-filter-offers-eight-of-the-resource-types.md) |
| C-AUD-10 | A | the log has no date filter | date_from and date_to are not honoured by the API, and the list offers none | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-11 | A, G, L | a failure entry shows its outcome badge and its status | an unknown id and a malformed id say "Audit entry not found" | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-12 | H | the log is read-only | no route changes or removes an entry, for a super-admin either | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-13 | A | user writes made in the console | one row each, with the acting admin, the address and the outcome | [trail.spec.ts](../../web/e2e/tests/console/audit-logs/trail.spec.ts) | ✅ |
| C-AUD-14 | A | role, event route and event type writes, including one made through the form, carry the acting admin | as the title says | [trail.spec.ts](../../web/e2e/tests/console/audit-logs/trail.spec.ts) | ✅ |
| C-AUD-15 | A | an update row holds the value before and after the change | as the title says | [trail.spec.ts](../../web/e2e/tests/console/audit-logs/trail.spec.ts) | ❌ [PLT-043](../planning/backlog/07-platform-infra/PLT-043-audit-rows-of-updates-carry-no-before-value.md) |
| C-AUD-16 | A | a refused write is recorded as a failure with the admin who sent it | as the title says | [trail.spec.ts](../../web/e2e/tests/console/audit-logs/trail.spec.ts) | ✅ |
| C-AUD-17 | A | two admins acting at once are told apart | each row names its own actor | [trail.spec.ts](../../web/e2e/tests/console/audit-logs/trail.spec.ts) | ✅ |
| C-AUD-20 | G, L | the list and an entry answered with 500 | an error is shown, not a blank page and not "no entries" | [access.spec.ts](../../web/e2e/tests/console/audit-logs/access.spec.ts) | ✅ |
| C-AUD-21 | H | an audit:read admin reads the list and every entry, and nothing in the log offers a change | as the title says | [access.spec.ts](../../web/e2e/tests/console/audit-logs/access.spec.ts) | ✅ |
| C-AUD-22 | H | an auth_event:read-only admin is not offered the Audit Log tab, and the audit routes and API refuse them | as the title says | [access.spec.ts](../../web/e2e/tests/console/audit-logs/access.spec.ts) | ❌ [UIX-276](../planning/backlog/14-frontend/UIX-276-monitoring-offers-both-tabs-to-anyone-who-may-read-either.md) |
| C-AUD-23 | H | an audit:read-only admin opening Monitoring lands on a tab they can use | as the title says | [access.spec.ts](../../web/e2e/tests/console/audit-logs/access.spec.ts) | ❌ [UIX-276](../planning/backlog/14-frontend/UIX-276-monitoring-offers-both-tabs-to-anyone-who-may-read-either.md) |
| C-AUD-24 | H | an admin with no audit permission gets "You don't have access" on Monitoring and the entry route, and 403 from the API | as the title says | [access.spec.ts](../../web/e2e/tests/console/audit-logs/access.spec.ts) | ✅ |
| C-AUD-25 | I | an entry id that is not this tenant's answers 404 | a write on another tenant is attributed to the root admin who made it | [access.spec.ts](../../web/e2e/tests/console/audit-logs/access.spec.ts) | ✅ |
| C-AUD-26 | J | Back from an entry returns to the same filtered, paged list | a reload of the entry stays on it | [access.spec.ts](../../web/e2e/tests/console/audit-logs/access.spec.ts) | ✅ |
| C-AUD-27 | K, L | axe and raw keys | the list, the open filters, the empty search and the details page | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-28 | K | keyboard only | Tab to the search and Filters, tick a filter with Space, Escape returns to Filters, Tab into a row and Enter opens the entry | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ✅ |
| C-AUD-29 | J | Clear search & filters also clears them from the URL | a reload shows the unfiltered list | [listing.spec.ts](../../web/e2e/tests/console/audit-logs/listing.spec.ts) | ❌ [UIX-277](../planning/backlog/14-frontend/UIX-277-clearing-listing-filters-leaves-them-in-the-url.md) |
| C-AUD-40 | B | — | — | — | ➖ read-only area: no form |
| C-AUD-41 | C | — | — | — | ➖ read-only area: no form (filter values are fixed lists; the API's refusals are in C-AUD-04) |
| C-AUD-42 | D | — | — | — | ➖ read-only area: no form (limits of the list are in C-AUD-07; the area has no date filter, C-AUD-10) |
| C-AUD-43 | E | — | — | — | ➖ read-only area: nothing is created |
| C-AUD-44 | F | — | — | — | ➖ no writes: the list, filters and details only |

### Console › Monitoring and auth-event logs (`C-MON`)

[Inventory](inventory.md#c18) · specs in [`web/e2e/tests/console/monitoring/`](../../web/e2e/tests/console/monitoring/) · 22 cases: 18 ✅, 4 ❌ on 4 tickets, 4 ➖ (run 2026-12-23, [report](reports/2026-12-23-d/summary.md)).

Scope: the Sign-in Logs tab (auth events), its details, filters, date ranges (API only, the console has no date control), paging, search, export and count. Read-only area. Events are found by the address of a sign-in the case made itself.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-MON-01 | A, J | the list shows event, category, severity, result, address and time | a row opens its details and Back returns | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-02 | A, L | the details page shows what the API holds | ids, category, severity, result, address, agent, description and time | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-03 | A, J | the Category, Severity and Result filters narrow the list and the API | invalid values are refused; they survive a reload | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-04 | A | date ranges | date_from and date_to bound the list inclusively, a window that holds nothing is empty, an inverted one too | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-05 | A, C | an unparseable date is refused, not silently ignored | as the title says | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ❌ [PLT-044](../planning/backlog/07-platform-infra/PLT-044-auth-events-list-ignores-an-unparseable-date-filter.md) |
| C-MON-06 | A | paging | limit and page, a page past the end, the clamp at 100, the total on request and off; the total is exact below the cap | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-07 | A, J | the pager shows the API total and moves between pages with the page in the URL | as the title says | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-08 | A | the search box finds events by type prefix or by address | as the title says | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ❌ [UIX-275](../planning/backlog/14-frontend/UIX-275-audit-and-sign-in-log-search-require-every-field-to-match.md) |
| C-MON-09 | A | the Timestamp header sorts the list | the order on screen is the order of the API | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ❌ [UIX-278](../planning/backlog/14-frontend/UIX-278-sign-in-log-sort-controls-do-nothing.md) |
| C-MON-10 | A, G, L | an unknown or malformed event id says "Event not found" | an event of this tenant opens by its id after a reload | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-11 | H | the list is read-only | no route changes or removes an event | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-12 | A | the API exports the filtered events as CSV and JSON, and the export itself is an event | as the title says | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-13 | A | the Export menu opens the export with the filters, from the API | as the title says | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ❌ [UIX-279](../planning/backlog/14-frontend/UIX-279-sign-in-log-export-opens-the-spa-not-the-api.md) |
| C-MON-14 | A | the count endpoint needs an event type and counts the tenant's events of it | as the title says | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-15 | A | Auth events past the 10,000 cap: the total stops at 10,000 with `total_is_estimate` and the pager shows "10,000+" | Capped total, flag, pager | — | ⬜ not run: the list counts exactly (the cap exists for users only, [DAT-027](../planning/backlog/09-data-models-performance/DAT-027-auth-event-and-audit-lists-count-the-whole-tenant-on-every-page.md)) and 10,001 events cannot be seeded through the API (it answers 429 after ~600 requests a minute) |
| C-MON-20 | G, L | the list and an event answered with 500 | an error is shown, not a blank page and not "no events" | [access.spec.ts](../../web/e2e/tests/console/monitoring/access.spec.ts) | ✅ |
| C-MON-21 | H | an auth_event:read admin reads the list, an event, the export and the count | nothing offers a change | [access.spec.ts](../../web/e2e/tests/console/monitoring/access.spec.ts) | ✅ |
| C-MON-22 | H | an audit:read-only admin is refused every auth event route, and the refused export leaves no export event | as the title says | [access.spec.ts](../../web/e2e/tests/console/monitoring/access.spec.ts) | ✅ |
| C-MON-23 | H | an admin with no monitoring permission gets "You don't have access" and 403 from the API | as the title says | [access.spec.ts](../../web/e2e/tests/console/monitoring/access.spec.ts) | ✅ |
| C-MON-24 | I | sign-ins in another tenant are not in this tenant's log, its list, its export or its count | the same sign-in here is | [access.spec.ts](../../web/e2e/tests/console/monitoring/access.spec.ts) | ✅ |
| C-MON-25 | J | Back from an event returns to the same filtered, paged list | a reload of the event or of the tab stays put | [access.spec.ts](../../web/e2e/tests/console/monitoring/access.spec.ts) | ✅ |
| C-MON-30 | K, L | axe and raw keys | the list, the open filters, the export menu, the empty search and the details page | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-31 | K | keyboard only | Tab to the search, Filters, Columns and Export; Escape returns to Export; Tab into a row and Enter opens the event | [logs.spec.ts](../../web/e2e/tests/console/monitoring/logs.spec.ts) | ✅ |
| C-MON-40 | B | — | — | — | ➖ read-only area: no form |
| C-MON-41 | D | — | — | — | ➖ read-only area: no form (limits of the list are in C-MON-06) |
| C-MON-42 | E | — | — | — | ➖ read-only area: nothing is created |
| C-MON-43 | F | — | — | — | ➖ no writes: the export is a read and is recorded as an event (C-MON-12) |

### Console › Dashboard (`C-DSH`)

[Inventory](inventory.md#c19) · specs in [`web/e2e/tests/console/dashboard/`](../../web/e2e/tests/console/dashboard/) · 20 cases: 18 ✅, 2 ❌ on 2 tickets (run 2026-12-23, [report](reports/2026-12-23-a/summary.md)).

Scope: the read-only dashboard: four tiles, the MFA banner, the shortcuts and Recent Activity. The page has no form and sends no write, so B, C, D, E and F do not apply and its server-error cases (G) are read failures. Cases compare what the tiles print with the responses the page received (other specs create users and clients in parallel, so totals are never compared with a later read).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-DSH-01 | A | The four tiles print what GET /dashboard/summary answered, and every section is there | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-02 | A | The summary counts the seeded users and clients (the stack has at least the QA operators and the console clients) | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-03 | A, L | Big numbers are grouped, and the lockout count reads right for 0, 1 and many (plural catalog copy) | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-04 | A | Recent Activity lists the latest five events as the API returned them; View all opens /monitoring?tab=logs | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-05 | A | An admin with two-factor enrolled sees the quiet confirmation, not the prompt | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-06 | A | Every shortcut goes where it says; Back returns to the dashboard | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-07 | A | View Documentation does something | It opens the documentation | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ❌ [UIX-255](../planning/backlog/14-frontend/UIX-255-dashboard-view-documentation-button-does-nothing.md) |
| C-DSH-08 | J | The page reloads without a prompt and keeps its state; the cards load again | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-20 | G, L | GET /dashboard/summary answers 500 (stubbed) | The four tiles read Unavailable, nothing spins forever, the rest of the page works | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-21 | G, L | The lockout count failing leaves the tile and its plain detail; the events feed failing says so | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-22 | G | The MFA status failing hides the banner instead of guessing; the page still loads | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-23 | A, L | An empty feed shows its empty state | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-30 | A, K, L | The prompt is shown; Set up MFA opens the identity app's account area in a new tab and leaves the console where it is | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-40 | H | Without tenant:read the summary is refused (403 from the browser) and the tiles say Unavailable | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-41 | H | Without auth_event:read the lockout count is never requested and no lockout detail is shown | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-42 | H | A role without the dashboard's read permissions is not shown error states for cards it was never meant to see | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ❌ [UIX-258](../planning/backlog/14-frontend/UIX-258-dashboard-shows-error-states-to-a-role-that-cannot-read-the-cards.md) |
| C-DSH-43 | H | The events feed is refused (403) to a role without auth_event:read | As described | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-50 | I | The summary has no tenant selector | Another tenant's dashboard is not addressable (404), and the page never asks for one | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-60 | K | Keyboard only | Tab reaches the shortcuts in order and Enter follows one | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-61 | K, L | Axe scan and raw-key check | The loaded dashboard | [dashboard.spec.ts](../../web/e2e/tests/console/dashboard/dashboard.spec.ts) | ✅ |
| C-DSH-90 | B | — | — | — | ➖ read-only area: no form |
| C-DSH-91 | C | — | — | — | ➖ read-only area: no form |
| C-DSH-92 | D | — | — | — | ➖ read-only area: no field (the dashboard has no search or filter) |
| C-DSH-93 | E | — | — | — | ➖ read-only area: nothing to duplicate |
| C-DSH-94 | F | — | — | — | ➖ no writes: the page sends only reads |

### Console › Workload identity (`C-WLI`)

[Inventory](inventory.md#c20) · specs in [`web/e2e/tests/console/workload-identity/`](../../web/e2e/tests/console/workload-identity/) · 54 cases: 47 ✅, 7 ❌ on 7 tickets (run 2026-12-23, [report](reports/2026-12-23-d/summary.md)).

Scope: federation create, edit, activate, deactivate and delete, the listing, details and the access rules around them. Create and update probe the issuer's OIDC discovery from the server, so the cases that save use `https://accounts.google.com` and need outbound HTTPS from the stack. `GET /clients/{id}/apis` returns empty API identifiers (the ticket behind C-WLI-18), so the other form cases answer that one request with the identifiers the API holds (`fixLinkedApiIdentifiers`).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-WLI-01 | A | create with every field | toast, back on the list, the API returns exactly what was entered, the audit log records it | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-02 | A | create inactive and with the defaults | Active off is saved, the subject claim defaults to sub, scopes and mapping stay empty | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-03 | B | empty form | Name, Client, Issuer URL, Audience and Subject pattern are required, each on its field, aria-invalid, and no POST | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-04 | B, D | whitespace-only Name, Audience and Subject pattern count as empty | as the title says | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-05 | C | issuer URL rules | http and a trailing slash are refused on the field with their own message; a non-URL is stopped; no POST | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-06 | C | subject pattern rules | a wildcard first, or too few literal characters before it, is refused; an exact value and an anchored wildcard pass | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-07 | C | attribute mapping rules | reserved and malformed target claims, an empty source or target, and more than 16 entries are refused on the editor | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-08 | D | boundary lengths on the form | Name 100/101, Description 2000/2001, Audience 512/513, Subject claim 100/101, Subject pattern 512/513, a scope of 128/129 | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-09 | D | the server limits agree with the form | Name, Description, Audience, Subject claim, Subject pattern, a scope, an issuer one over the limit are 400; the limit itself passes the length rule | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-10 | D | padded and multi-byte values | a name with spaces around it is saved trimmed; 50 accented characters (100 bytes) save through the form | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-11 | E, G | a federation name is unique in the tenant, case included | the form shows the 409 on Name, nothing is created twice | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-12 | F | double click Create Federation | one POST, one federation | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-13 | G, L | create answered with 500 | the error is shown, the values are kept, the button works again, nothing is created | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-14 | G | real refusals | an issuer that is not an OIDC issuer is shown on Issuer URL; an audience that is not a linked API on Audience; nothing is created | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-15 | A, C | a client with no linked API says so, offers no quick-fill and cannot be saved | as the title says | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-16 | C | an inactive API cannot be the audience | the quick-fill leaves it out and the server refuses it | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-17 | C | a value that is not a URL shows the form's own message on Issuer URL, not the browser's tooltip | as the title says | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ❌ [UIX-280](../planning/backlog/14-frontend/UIX-280-url-inputs-show-the-browsers-tooltip-instead-of-the-forms-message.md) |
| C-WLI-18 | A | a client with a linked, active API is offered that API as the audience, and the form saves with it | as the title says | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ❌ [IAM-042](../planning/backlog/05-iam-pdp-grpc-federation/IAM-042-client-apis-list-omits-the-api-identifier-so-the-federation-form-cannot-save.md) |
| C-WLI-19 | D | a name of 100 characters is accepted whatever the characters | 100 accented letters and 100 emoji save, as 100 ASCII letters do | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-WLI-20 | A, C | Browse adds a typed scope to the field | a scope over 128 characters typed in the field is refused | [create.spec.ts](../../web/e2e/tests/console/workload-identity/create.spec.ts) | ✅ |
| C-WLI-30 | A, J | the list shows federation, issuer host, subject pattern, scopes, status and age | search by name, the Status filter and a reload | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-31 | A | a scope-less federation says None | search is by name only, case-insensitive and by substring | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-32 | A | the details page shows the header, the Trust tab and the Issued Token tab with what the API holds | as the title says | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-33 | G, L | an unknown or malformed id says "Federation not found" on details and on edit | as the title says | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-34 | A | paging | 10 rows a page; a page past the end is empty; the total matches the API | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-40 | A | edit | the client is fixed; change name, description, pattern, scopes and mapping; toast; the API has it | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-41 | B, C | edit | required fields cleared, a trailing-slash issuer, a bad pattern and a reserved mapping target are refused; no PUT | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-42 | E, G | edit | another federation's name is a 409 shown on Name; the server limits are the create limits | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-43 | F, G | edit | double click Save Changes sends one PUT; a 500 keeps the values and re-enables the button | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-44 | J | edit | Cancel and Back on a dirty form ask first; reload asks first; after Save a reload shows the saved value | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-45 | A, J | a mapping row edited in the editor and removed is saved as removed | an unsaved row prompts | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-50 | A | deactivate says what stops | Activate confirms too; both are toasted and saved, every other field kept | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-51 | A, J | the details page offers Edit and the menu | Cancel and Escape on the confirm send nothing | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-52 | A | delete types the name to confirm | toast, gone from the list and the API | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-53 | F | double click on the Deactivate, Activate and Delete confirms | one PUT, one PUT, one DELETE | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-54 | G | status and delete answered with 500, and a delete of a federation already deleted (404) | shown, nothing claims success, the row stays | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-55 | A | a deactivated federation can be edited and stays deactivated | as the title says | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ✅ |
| C-WLI-56 | A | deleting the client takes its federations with it, or is refused | a trust rule never outlives its client | [manage.spec.ts](../../web/e2e/tests/console/workload-identity/manage.spec.ts) | ❌ [IAM-043](../planning/backlog/05-iam-pdp-grpc-federation/IAM-043-deleting-a-client-leaves-its-workload-identity-federations.md) |
| C-WLI-60 | H | a workload-identity-federation:read admin sees the list and details but not New Federation | create and edit are refused | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ✅ |
| C-WLI-61 | H | the same admin is offered View Details only in the row menu, and no Edit, status or menu on the details header | as the title says | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ❌ [UIX-281](../planning/backlog/14-frontend/UIX-281-workload-identity-menus-offered-to-a-read-only-admin.md) |
| C-WLI-62 | H | the same admin's browser sends create, update, delete | every write is 403 and nothing changes; reads still work | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ✅ |
| C-WLI-63 | H | an admin with no federation permission gets "You don't have access" and 403 on every read | as the title says | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ✅ |
| C-WLI-64 | H | an admin who may write but has no step-up (password only) is refused create, update and delete | as the title says | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ✅ |
| C-WLI-65 | H | an admin who may create federations cannot mint scopes they do not hold | a federation allowing a scope outside the admin's own permissions is refused | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ❌ [IAM-044](../planning/backlog/05-iam-pdp-grpc-federation/IAM-044-federation-create-grants-scopes-the-admin-and-the-client-do-not-hold.md) |
| C-WLI-66 | I | another tenant's client and API cannot back a federation here | ids that are not this tenant's are 404 on read, update and delete | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ✅ |
| C-WLI-67 | I, E | a federation name another tenant would use is free here | names are unique per tenant (the same name on this tenant's own client is not) | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ✅ |
| C-WLI-68 | G, L | the list and a federation answered with 500 | an error is shown, not a blank page and not "no federations" | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ✅ |
| C-WLI-69 | J | a dirty create form | Cancel and Back ask first, a reload asks first and shows an empty form | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ✅ |
| C-WLI-70 | K | keyboard only | New Federation, every field in order, the client from the list, Create Federation | [a11y.spec.ts](../../web/e2e/tests/console/workload-identity/a11y.spec.ts) | ✅ |
| C-WLI-71 | K | keyboard only | the row menu to Deactivate, confirm with Enter; focus returns to the opener | [a11y.spec.ts](../../web/e2e/tests/console/workload-identity/a11y.spec.ts) | ✅ |
| C-WLI-72 | K | keyboard only | Tab into a row and Enter opens the federation; Tab to the tabs and arrow between them | [a11y.spec.ts](../../web/e2e/tests/console/workload-identity/a11y.spec.ts) | ✅ |
| C-WLI-73 | K, L | axe and raw keys | the list, details tabs, create and edit forms (empty, with errors), every dialog and the toast | [a11y.spec.ts](../../web/e2e/tests/console/workload-identity/a11y.spec.ts) | ✅ |
| C-WLI-74 | K | the attribute mapping editor | Add, type in both boxes, Remove mapping, all by keyboard; the controls are named | [a11y.spec.ts](../../web/e2e/tests/console/workload-identity/a11y.spec.ts) | ✅ |
| C-WLI-75 | J | after a create, the browser Back shows an empty form and sends nothing | as the title says | [access.spec.ts](../../web/e2e/tests/console/workload-identity/access.spec.ts) | ❌ [UIX-282](../planning/backlog/14-frontend/UIX-282-workload-identity-form-keeps-submitted-values-after-back.md) |

### Console › Messaging providers (`C-MSG`)

[Inventory](inventory.md#c21) · specs in [`web/e2e/tests/console/messaging/`](../../web/e2e/tests/console/messaging/) · 42 cases: 32 ✅, 10 ❌ on 4 tickets, 3 ➖ (run 2026-12-23, [report](reports/2026-12-23-c/summary.md)).

Scope: The email (SMTP) and SMS provider configure forms, the delivery tabs, and the access rules around them. The config is one row per tenant: there is no create, delete or id.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-MSG-01 | A | happy path | every field saved as entered, shown on the delivery tab, returned by the API | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-02 | A | the password is write-only | never in the API, the delivery tab or the form after saving; blank keeps it and is not sent | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-03 | A | the Show password toggle reveals only what was typed in this session | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-04 | A | the empty state offers Configure; the delivery tab and /email-config/status agree after a save | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-05 | B | an empty From Address | its own message, the summary counts it, aria-invalid, no PUT | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ❌ [UIX-286](../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-06 | C | format rules | addresses, port and logo URL each show their message, no PUT | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-07 | C | a logo URL that is not http(s) is refused by the form (javascript:, data:, a bare host) | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-08 | D | port 0, 1, 65535 and 65536 | the bounds the form and the server agree on | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-09 | D | the server refuses out-of-range and malformed values the same way (crafted requests) | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-10 | D | a 255-character host, user name and sender name are saved | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-11 | D | a 256-character host, user name or sender name is refused on the field before any request | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ❌ [UIX-286](../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-12 | D | leading and trailing spaces in the host and addresses are not stored | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ❌ [PLT-047](../planning/backlog/07-platform-infra/PLT-047-messaging-config-apis-store-values-the-forms-refuse.md) |
| C-MSG-13 | F | double click Save Changes sends exactly one PUT | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-14 | G | a 500 on save | the message is shown, the form keeps its values and is usable, nothing claims success | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-15 | G | a real 400 from the server (a field the form lets through) | its reason is shown on the form | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ❌ [UIX-286](../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-16 | J | reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-17 | K | keyboard only | Tab through the fields in order, change the encryption with the keys, Enter saves | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-18 | K, L | axe and raw-key scan | the delivery tab, the form, the form with every error, the discard dialog | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ✅ |
| C-MSG-19 | D | a sender name of 200 accented letters (400 bytes, 200 characters) is saved as typed | As the steps state; see the spec. | [email.spec.ts](../../web/e2e/tests/console/messaging/email.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-MSG-31 | A | happy path (Twilio) | every field saved as entered, shown on the delivery tab, returned by the API | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-32 | A | the From Number is stored in E.164 whatever way it is typed | As the steps state; see the spec. | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-33 | A | each provider shows its own credential labels and only the sender fields it uses; Log (testing) takes no credentials | As the steps state; see the spec. | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-34 | A | the auth token is write-only | never in the API, the delivery tab or the form after saving; blank keeps it and is not sent | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-35 | B | switching provider needs the new provider's secret | its own message on the field, no PUT | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-36 | B | the form shows an error summary that counts the invalid fields | As the steps state; see the spec. | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ❌ [UIX-286](../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-37 | C | format rules | a From Number that is not a phone number, a negative daily limit | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-38 | D | Account SID 255/256, Sender ID 50/51 (Vonage), daily limit 0 and -1 | As the steps state; see the spec. | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-39 | D | the server refuses what it can check | unknown provider, SID or number past the limits | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-40 | D | the server refuses a negative daily send limit, a From Number that is not a phone number and a provider switch without the new secret | As the steps state; see the spec. | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ❌ [PLT-047](../planning/backlog/07-platform-infra/PLT-047-messaging-config-apis-store-values-the-forms-refuse.md) |
| C-MSG-41 | F | double click Save Changes sends exactly one PUT | As the steps state; see the spec. | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-42 | G | a 500 on save | the message is shown, the form keeps its values and is usable, nothing claims success | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-43 | G | a real 400 from the server | its reason is shown on the form | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ❌ [UIX-286](../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-44 | J | reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | As the steps state; see the spec. | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-45 | K | keyboard only | the provider select opens, moves and chooses with the keys and keeps focus; Enter saves | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-46 | K, L | axe and raw-key scan | the delivery tab (empty and configured), the form, the form with errors, the discard dialog | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ✅ |
| C-MSG-47 | D | a Sender ID of 40 accented letters (80 bytes, 40 characters) is saved as typed; the limit is 50 characters | As the steps state; see the spec. | [sms.spec.ts](../../web/e2e/tests/console/messaging/sms.spec.ts) | ❌ [IAM-040](../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-MSG-100 | H | an admin with only the read permissions sees both tabs, no Configure button; the configure routes are refused | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/messaging/access.spec.ts) | ❌ [UIX-290](../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-MSG-101 | H | the same admin's browser reads the configs (200) and is answered 403 to a save; nothing changes | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/messaging/access.spec.ts) | ✅ |
| C-MSG-102 | H | an admin with no messaging permission gets "You don't have access" on /messaging and 403 from the API | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/messaging/access.spec.ts) | ✅ |
| C-MSG-105 | J | the selected tab is part of the URL and survives a reload | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/messaging/access.spec.ts) | ✅ |
| C-MSG-106 | K | keyboard only | the arrow keys move between the tabs, Tab reaches Configure, Enter opens the form | [access.spec.ts](../../web/e2e/tests/console/messaging/access.spec.ts) | ✅ |
| C-MSG-107 | K, L | axe and raw-key scan of the page with each tab open | As the steps state; see the spec. | [access.spec.ts](../../web/e2e/tests/console/messaging/access.spec.ts) | ✅ |
| C-MSG-190 | E | Duplicate of a unique field | The config is one row per tenant: there is nothing to duplicate. | — | ➖ |
| C-MSG-191 | I | Another tenant's config | No route carries an id: the config is addressed by the caller's tenant only, and no other tenant's admin can be signed in from the suite. Covered by `handler_config_tenant_test.go`. | — | ➖ |
| C-MSG-192 | A | Create or delete the config; a Send test message | Neither exists: a first save creates the row, and the console has no test-send. A delivered message is not checked either: the stack's outbound policy refuses a loopback SMTP sink, and no real mail may be sent. | — | ➖ |

### Console › Tenant settings (`C-TNS`)

[Inventory](inventory.md#c22) · specs in [`web/e2e/tests/console/tenant-settings/`](../../web/e2e/tests/console/tenant-settings/) · 45 cases: 38 ✅, 7 ❌ on 6 tickets (run 2026-12-23, [report](reports/2026-12-23-a/summary.md)).

Scope: the Rate Limits, Audit and Maintenance panels and the General tab (URLs and members of the current tenant). The panels edit the stack's root-tenant config, which every other spec shares: the cases run in one worker, save only values that cannot disturb another test (rate limiting and maintenance stay off, audit stays on; the Enabled switches are checked with the request stubbed) and put the snapshot back after each case. The QA admins are super-admins of the root tenant but not members of it, so the General tab's member list is refused by the server (UIX-257); the member flows themselves run on the same component in the Tenants area (C-TEN-60…88).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| C-TNS-01 | A | Rate limits | Requests, window and per-IP saved; the API returns exactly what was entered | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-02 | A | Rate limits | The Enabled switch is sent as entered (the request is stubbed so rate limiting never turns on for the stack) | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-03 | A | Audit | Retention, log level and PII masking saved; the API returns exactly what was entered | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-04 | A, J | Maintenance | Message and schedule saved (maintenance stays off); the datetimes round-trip through a reload | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-05 | A | Maintenance | Clearing the schedule saves null for both | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-06 | A | Maintenance | The Enabled switch is sent as entered (stubbed, so the tenant is never put into maintenance) | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-10 | B | Maintenance | An empty message is refused with "Message is required"; no request | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-11 | C | Maintenance | A scheduled end that is not after the start is refused; no request | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-12 | C | Numbers below 1 are refused with "Must be at least 1" on all three number fields; no request | As described | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-13 | D | Boundaries the client and the server share | 1 and the maximum are saved, for every number | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-14 | D | A maintenance message over 500 characters is refused on the field; no request | As described | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-15 | D | The server enforces its own bounds (crafted requests) | 0 and one past the maximum, unknown keys, wrong types, empty bodies | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-16 | D | A number above the server's maximum is refused on the field before a request is sent | As described | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ❌ [UIX-253](../planning/backlog/14-frontend/UIX-253-settings-forms-lack-the-server-bounds-and-the-whitespace-rule.md) |
| C-TNS-17 | D | A whitespace-only maintenance message is refused on the field before a request is sent | As described | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ❌ [UIX-253](../planning/backlog/14-frontend/UIX-253-settings-forms-lack-the-server-bounds-and-the-whitespace-rule.md) |
| C-TNS-18 | D | Clearing a number field leaves it empty so a new number can be typed | As described | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ❌ [UIX-270](../planning/backlog/14-frontend/UIX-270-settings-number-inputs-reset-an-empty-field-to-1.md) |
| C-TNS-20 | F | Rate-limit | A double click on Save Changes sends exactly one PUT | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-21 | F | Audit | A double click on Save Changes sends exactly one PUT | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-22 | F | Maintenance | A double click on Save Changes sends exactly one PUT | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-23 | G, L | Rate-limit | PUT answers 500 (stubbed): error toast, no success, the values stay, Save Changes is usable again | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-24 | G, L | Audit | PUT answers 500 (stubbed): error toast, no success, the values stay, Save Changes is usable again | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-25 | G, L | Maintenance | PUT answers 500 (stubbed): error toast, no success, the values stay, Save Changes is usable again | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-26 | G | A real 4xx | The server refuses a value the form let through; the message is shown, the value stays, nothing is saved | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-27 | G, L | Rate-limit | When the config cannot be loaded the panel says so and offers no form (it never saves defaults) | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-28 | G, L | Audit | When the config cannot be loaded the panel says so and offers no form (it never saves defaults) | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-29 | G, L | Maintenance | When the config cannot be loaded the panel says so and offers no form (it never saves defaults) | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-30 | J | An unsaved edit asks before the page is reloaded | As described | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ❌ [UIX-254](../planning/backlog/14-frontend/UIX-254-settings-panels-drop-unsaved-edits-without-a-prompt.md) |
| C-TNS-31 | J | Nothing is written by a reload or by switching tabs with an unsaved edit | As described | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-32 | J | The open tab is in the URL | It survives a reload; the default tab leaves no ?tab=; an unknown tab falls back to the default | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-33 | J | One press of Back returns to the previous tab | As described | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ❌ [UIX-256](../planning/backlog/14-frontend/UIX-256-settings-tab-change-adds-two-history-entries.md) |
| C-TNS-40 | K | Keyboard only | Tab to the fields, type, toggle the switch with Space, Enter saves | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-41 | K | Keyboard only | The Log Level select opens with Enter, ArrowDown picks, focus stays on it; Save with the keyboard | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-42 | K | The tabs are reachable by keyboard | ArrowRight moves between them and shows the panel | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-43 | K, L | Axe scan and raw-key check | Every tab, with errors shown and in the load-failed state | [panels.spec.ts](../../web/e2e/tests/console/tenant-settings/panels.spec.ts) | ✅ |
| C-TNS-50 | A | General is the default tab | The tenant's console and login URLs and the members card, beside the three panel tabs | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-51 | A | The members card lists the current tenant's members for an admin who holds tenant:read | As described | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ❌ [UIX-257](../planning/backlog/14-frontend/UIX-257-settings-general-members-fail-for-an-admin-who-is-not-a-member.md) |
| C-TNS-52 | G | A real 4xx on Add Member | The server refuses a non-member admin; the message is shown, the dialog and the ticked user stay, nothing is added | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-53 | A | Invite a member from the settings page (the send is stubbed | The stack has no email provider): payload and toast | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-54 | G | POST members answers 500 (stubbed) from the settings page | Error toast, the dialog stays, nothing added | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-55 | J | The General tab survives a reload (the default tab has no ?tab=) | As described | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-56 | K, L | Axe scan and raw-key check | The General tab and the add and invite dialogs | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-60 | H | A tenant:read-only admin sees only the General tab; the panel URLs fall back to it | As described | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-61 | H | A tenant-setting:read-only admin sees the three panels but no General tab | As described | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-62 | H | A user with neither tenant-setting:read nor tenant:read is refused the page; the API answers 403 | As described | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-63 | H | A read-only admin is not offered Save Changes (the panels are read-only for a role that cannot update) | As described | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ❌ [UIX-269](../planning/backlog/14-frontend/UIX-269-tenant-and-settings-pages-offer-actions-the-role-cannot-perform.md) |
| C-TNS-64 | H | Writes from a read-only session are refused by the server (403, step-up held), nothing changes | As described | [general.spec.ts](../../web/e2e/tests/console/tenant-settings/general.spec.ts) | ✅ |
| C-TNS-90 | E | — | — | — | ➖ no unique field: each panel is one config per tenant |
| C-TNS-91 | I | — | — | — | ➖ no id on any settings route: a config belongs to the caller's tenant; the members card is the Tenants area's component, isolated in C-TEN-79 and C-TEN-140 |

### Identity › Sign-in flows (`I-LGN`)

[Inventory](inventory.md#c23) · specs in [`web/e2e/tests/identity/sign-in/`](../../web/e2e/tests/identity/sign-in/) · 75 cases: 71 ✅, 4 ❌ on 4 tickets (run 2026-12-23, [report](reports/2026-12-23-e/summary.md)).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-LGN-01 | A | a username signs in | lands on the account, and the session is live | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-02 | A | the email address signs in as well as the username | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-03 | A | login_hint pre-fills the identifier; the links keep the query | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-04 | A | the page and the browser tab say what they are | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-05 | B | both fields empty | an error under each, both invalid, no request | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-06 | B | one field empty | only that field is flagged, no request | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-07 | C | the identifier takes a username or an email | so no format rule applies | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-08 | D | the identifier stops at 255 characters on the client; 255 reaches the server | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-09 | D | whitespace | unicode and padded identifiers get the same refusal as a stranger | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-10 | D | the password stops at 128 characters on the server | and says why | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ❌ [UIX-247](../planning/backlog/14-frontend/UIX-247-sign-in-password-over-128-shows-bare-validation-failed.md) |
| I-LGN-11 | F | a double click on Sign in sends one request | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-12 | G | a 500 shows an error | keeps the values and re-enables the button | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-13 | G | wrong credentials | one message, the form stays | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-14 | H | suspended | inactive and pending accounts cannot sign in, with the right password | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-15 | H | an account that is activated again can sign in | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-16 | H | an unverified email is sent to the verification step | not signed in | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ❌ [UIX-246](../planning/backlog/14-frontend/UIX-246-unverified-email-sign-in-has-no-way-forward.md) |
| I-LGN-17 | H | a client that has been disabled signs nobody in | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-18 | I | a user of one tenant cannot sign in on another tenant | by host or by client | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-19 | J | reload clears the form; a signed-in browser is not shown the form again | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-20 | K | Tab order and Enter sign in without a pointer; axe on the form and its error | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-21 | K | the empty-submit errors are announced and the page passes axe | As stated | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-22 | L | no raw translation key on /login | with errors, or on the redirect shell | [password.spec.ts](../../web/e2e/tests/identity/sign-in/password.spec.ts) | ✅ |
| I-LGN-30 | A | five wrong passwords lock the account; the right one is refused while locked | As stated | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-31 | A | an admin unlock lets the right password in again | As stated | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ❌ [AUN-026](../planning/backlog/03-authn-mfa-sessions/AUN-026-admin-unlock-does-not-unlock-sign-in.md) |
| I-LGN-32 | H | the lockout is the account's, not the browser's | another IP is refused too | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-33 | A | a name that does not exist is counted and locked like a real one | step for step | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-34 | A | a locked sign-in offers the way out | reset the password or use a backup code | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ❌ [AUN-025](../planning/backlog/03-authn-mfa-sessions/AUN-025-lockout-answer-carries-no-account-locked-code.md) |
| I-LGN-40 | G | past the credential limit the form shows a throttle message | not a raw error | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-41 | A | the throttle is per IP | another IP signs in at the same moment | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-50 | A | sign-in answers a stranger and a wrong password alike | in the same time class | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-51 | A | a suspended account answers a wrong password like a stranger; only the right password learns the state | As stated | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-60 | A | a return_to that points off-site is ignored after sign-in | As stated | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-61 | A | an authorize request with an unregistered redirect_uri never redirects there | As stated | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-62 | A | a registered redirect_uri is followed | with the state the relying party sent | [protection.spec.ts](../../web/e2e/tests/identity/sign-in/protection.spec.ts) | ✅ |
| I-LGN-70 | B | Verify stays disabled until the code is complete | nothing is sent | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-71 | C | the code field takes digits only and no more than six | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-72 | G | a wrong code is refused | the step stays, the right code then signs in | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-73 | F | a double click on Verify sends one request | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-74 | G | a 500 on Verify shows an error and keeps the code | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-75 | A | a code that was used is refused the second time (single use) | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-76 | A | a backup code works once and then never again | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-77 | J | reload on the MFA step goes back to the password form and sends nothing | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-78 | J | Cancel returns to the password form with the challenge dropped | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-79 | K | the step is keyboard-only and passes axe; no raw keys | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-80 | A | the new password is set | signs in, and the temporary one is dead | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-81 | B | both fields empty | an error each, no request | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-82 | C | a confirmation that differs is refused | no request | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-83 | D | the length limits come from the tenant policy | min-1 and max+1 refused, min and max accepted | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-84 | D | a password of exactly the minimum length is accepted by the server | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-85 | F | a double click on Set new password sends one request | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-86 | G | a 500 is shown and the values are kept; a password the server refuses is shown on the page | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-87 | J | reload mid-step goes back to the sign-in form; Back to sign in does too | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-88 | K | keyboard-only | axe with the errors shown, no raw keys | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-90 | B | no number | Send Code is not offered and Enter sends nothing | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-91 | C | a number that is not a phone number is refused by the server | with a message | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-92 | A | a number nobody owns gets the same answer as a real one (no enumeration) | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-93 | B | the code needs six digits before Verify & Sign In is offered; wrong codes are refused | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-94 | K | axe and raw keys on both states of the page | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-100 | B | empty form | Recover Account is not offered and Enter sends nothing | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-101 | C | an email that is not one is refused on the field | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-102 | G | a wrong backup code is refused and the code field keeps what was typed | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-103 | A | the bare /recovery link of the lockout page works | the tenant's own client is used | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-104 | K | axe and raw keys on the recovery form | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-110 | A | the link arrives by email | signs in once, and then is dead | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-111 | B | the sign-in link button needs the identifier first | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-112 | C | a username is not an address | the link needs an email | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-113 | A | an address nobody owns sees the same page and no mail is sent | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-114 | F | a double click on the link button sends one request and one mail | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-115 | G | a tampered or incomplete link shows the invalid-link state | not a session | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-116 | K | keyboard-only request | axe and raw keys on the "check your email" state | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-120 | K | /account-locked passes axe and has no raw keys | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-121 | K | /too-many-requests passes axe and has no raw keys | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-122 | K | /tenant-unavailable passes axe and has no raw keys | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-123 | K | /no-access passes axe and has no raw keys | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-124 | K | an unknown address shows the 404 page to a signed-in user and the sign-in form to a guest | As stated | [steps.spec.ts](../../web/e2e/tests/identity/sign-in/steps.spec.ts) | ✅ |
| I-LGN-130 | E | — | — | — | ➖ no unique fields on the sign-in forms |
| I-LGN-131 | A | Wait out the 30-minute lock, sign in again | Unlocked by time | — | ➖ not run: the lock lasts 30 minutes and the stack has no clock control (the admin unlock is I-LGN-31) |

### Identity › Registration (`I-SGN`)

[Inventory](inventory.md#c24) · specs in [`web/e2e/tests/identity/registration/`](../../web/e2e/tests/identity/registration/) · 55 cases: 47 ✅, 8 ❌ on 6 tickets (run 2026-12-23, [report](reports/2026-12-23-e/summary.md)).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-SGN-01 | A | an email and a password create the account and lead to the verification step | As stated | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ❌ [AUN-023](../planning/backlog/03-authn-mfa-sessions/AUN-023-signup-and-invite-send-the-email-as-the-username.md) |
| I-SGN-02 | A | the public API creates the account | mails a code, and the account verifies and signs in | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-03 | B | nothing filled | an error under each required field, no request | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-04 | B | a registration flow that asks for full name and phone requires both | As stated | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-05 | C | a malformed email | a short or mismatched password and an unticked box are each refused | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-06 | C | a phone number needs a country code and 7 to 15 digits | As stated | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-07 | D | the email stops at 254 characters on the client | as the server has it at 254 | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ❌ [UIX-248](../planning/backlog/14-frontend/UIX-248-signup-email-limit-255-client-254-server.md) |
| I-SGN-08 | D | the server takes an email of 254 characters and refuses 255 | As stated | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-09 | D | the password limits come from the tenant policy | min-1 and max+1 refused on the form, min and max accepted | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-10 | D | full name stops at 255 | whitespace-only counts as empty, unicode passes the form | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-11 | E | a username or an email that is taken is refused with a 409 | in any letter case | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-12 | E | uniqueness is per tenant | the same email signs up in two tenants | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-13 | E | sign-up answers an address that exists like one that does not | As stated | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ❌ [AUN-027](../planning/backlog/03-authn-mfa-sessions/AUN-027-signup-reveals-which-emails-are-registered.md) |
| I-SGN-14 | F | a double click on Create account sends one request | As stated | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-15 | G | a 500 shows an error | keeps the values, claims no success | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-16 | G | the server's own refusals (a common password) are shown on the Password field | As stated | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ❌ [AUN-023](../planning/backlog/03-authn-mfa-sessions/AUN-023-signup-and-invite-send-the-email-as-the-username.md) |
| I-SGN-17 | H | a tenant with self sign-up closed refuses the sign-up | and its sign-in page offers no link to it | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-18 | I | an account of one tenant does not exist in another | sign-in and the emailed code are refused there | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-19 | J | reload clears a half-filled form and sends nothing; the sign-in link keeps the flow | As stated | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-20 | K | the form is keyboard-only and passes axe | with and without its errors | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-21 | L | no raw translation key on the form | its errors or the invalid-link page | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ✅ |
| I-SGN-22 | A | a registration flow's link loads its requirements from the server | As stated | [signup.spec.ts](../../web/e2e/tests/identity/registration/signup.spec.ts) | ❌ [AUN-024](../planning/backlog/03-authn-mfa-sessions/AUN-024-registration-context-endpoint-panics.md) |
| I-SGN-30 | A | the emailed code verifies the address; the account then signs in | As stated | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-31 | B | no code | an error and no request | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-32 | C | the code field takes digits only | six at most, and five digits are refused in a sentence | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ❌ [UIX-249](../planning/backlog/14-frontend/UIX-249-verification-code-and-profile-fields-show-validator-defaults.md) |
| I-SGN-33 | D | a six-digit code is the only length the page sends | As stated | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-34 | G | a wrong code is refused | the page stays, the right code then works | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-35 | G | a 500 on Verify shows an error | keeps the code, claims no success | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-36 | F | a double click on Verify email sends one request | As stated | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-37 | A | Resend sends a new code by email; the new one verifies | As stated | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-38 | A | a code works once; the same code a second time is refused | As stated | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-39 | A | asking for a code is answered alike for a stranger | an unverified and a verified address | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-40 | H | guessing is throttled | past the credential limit the answer is 429, not another 401 | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-41 | I | another tenant cannot verify the address with the code | As stated | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-42 | J | reload keeps the address and empties the code; Back to login leaves without a request | As stated | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-43 | K | keyboard-only verification; axe and raw keys on the page and its success state | As stated | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-44 | B | the API refuses a sign-up with nothing in it | field by field | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-45 | D | the API takes a 255-character username and refuses 256 | As stated | [verify-email.spec.ts](../../web/e2e/tests/identity/registration/verify-email.spec.ts) | ✅ |
| I-SGN-50 | A | an invited person sets a password and has an account | As stated | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ❌ [AUN-023](../planning/backlog/03-authn-mfa-sessions/AUN-023-signup-and-invite-send-the-email-as-the-username.md) |
| I-SGN-51 | B | nothing filled | an error under each field, no request | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-52 | C | a mismatched confirmation and a short password are refused | no request | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-53 | D | password limits from the tenant policy | min-1 and max+1 refused, min and max sent | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-54 | F | a double click on Create account sends one request | As stated | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-55 | G | a 500 shows an error and keeps the form | As stated | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-56 | G | a wrong token | a link with parts missing, or a revoked invitation cannot be used | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-57 | H | signed in as someone else | the invitation asks to sign out first | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-58 | I | an invitation makes its account in the invited tenant wherever the link is opened | and works once | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-59 | K | keyboard-only | axe and raw keys on the invitation form and its errors | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-60 | A | first name | last name and gender are saved on the account | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-61 | B | nothing filled | an error under each field, no request | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-62 | D | a last name over 100 characters is refused on the form; unicode names are saved | As stated | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-63 | F, G | a double click sends one request; a 500 shows an error and keeps the values | As stated | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-64 | K | the step is keyboard-only; axe and raw keys with and without errors | As stated | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-65 | J | reload on the profile step stays on it; the half-typed names are gone and nothing is sent | As stated | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ✅ |
| I-SGN-67 | D | a first and a last name of 100 characters each | as the fields allow, are saved | [invite-profile.spec.ts](../../web/e2e/tests/identity/registration/invite-profile.spec.ts) | ❌ [UIX-250](../planning/backlog/14-frontend/UIX-250-profile-step-display-name-over-100-has-no-field.md) |
| I-SGN-90 | A | Verification code and invitation expire (24 h and 3 days) | Refused after the TTL | — | ➖ not run: no clock control; a tampered `expires` and a spent code are refused (I-SGN-38, I-SGN-56) |

### Identity › Password reset (`I-PWR`)

[Inventory](inventory.md#c25) · specs in [`web/e2e/tests/identity/password-reset/`](../../web/e2e/tests/identity/password-reset/) · 30 cases: 29 ✅, 1 ❌ on 1 tickets (run 2026-12-23, [report](reports/2026-12-23-e/summary.md)).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-PWR-01 | A | the address gets an email with a reset link | and the page says to check it | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-02 | B | no address | an error and no request | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-03 | C | an address that is not one is refused | no request | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-04 | D | 254 characters pass the form | 255 and 256 do not; the server takes up to 254 | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-05 | F | a double click on Send reset instructions sends one request and one mail | As stated | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-06 | G | a 500 shows an error and keeps the address; a 429 is explained | As stated | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-07 | A | an unknown address gets the same answer as a real one | in the same time class, and no mail | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-08 | H | only an active account is mailed a link; inactive | suspended and pending ones are answered alike and mailed nothing | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ❌ [AUN-028](../planning/backlog/03-authn-mfa-sessions/AUN-028-reset-link-is-mailed-to-inactive-suspended-and-pending-accounts.md) |
| I-PWR-09 | I | a user of one tenant asking through another tenant gets the same answer and no mail | As stated | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-10 | J | reload empties the form; Back to login keeps the sign-in query | As stated | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-11 | K | keyboard-only request; axe on the form | its error and the sent state | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-12 | L | no raw translation key on the form | its errors or the sent state | [forgot.spec.ts](../../web/e2e/tests/identity/password-reset/forgot.spec.ts) | ✅ |
| I-PWR-30 | A | the link opens the form for the account | the new password signs in, the old one does not | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-31 | B | nothing filled | an error under each field, no request | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-32 | C | a short password and a mismatched confirmation are refused | no request | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-33 | D | min-1 and max+1 characters are refused on the form | from the tenant policy | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-34 | D | a password of exactly the policy's minimum is saved by the server and signs in | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-35 | E | the password the account already has is refused as reused | on the Password field | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-36 | F | a double click on Reset password sends one request | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-37 | G | a 500 shows an error and keeps the form; the link still works after; a refused password is shown on its field | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-38 | A | a link works once; the same link a second time is invalid | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-39 | A | a tampered link (token | signature, expiry, missing part) is invalid and changes nothing | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-40 | A | asking again invalidates the earlier link; the newest works | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-41 | H | a link for an account that has since been suspended does not reset it | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-42 | I | a tenant's link cannot be re-aimed at another tenant | and a link only ever resets the account it names | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-43 | J | reload keeps the form but empties the fields; Back after the reset does not resubmit | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-44 | A | a return_to that points off-site is not followed after the reset | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-45 | K | keyboard-only reset; axe on the form | its errors, the success and the invalid page | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-46 | L | no raw translation key on any state of the reset page | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-47 | A | the signed-in account page can send itself a reset link | As stated | [reset.spec.ts](../../web/e2e/tests/identity/password-reset/reset.spec.ts) | ✅ |
| I-PWR-90 | A | Reset link expires after 1 hour | Refused after the TTL | — | ➖ not run: no clock control; a link with a changed or past `expires` is refused (I-PWR-39), and a newer request kills the older link (I-PWR-40) |

### Identity › Sessions (`I-SES`)

[Inventory](inventory.md#c26) · specs go in `web/e2e/tests/identity/sessions/` · status: specs written and run green (known bugs on tickets); committed report pending. Existing coverage: session.spec.ts (console logout ends the session).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-SES-01 | A | List shows each sign-in; Revoke → Confirm revoke | Toast "Session revoked"; row gone; revoked sign-in 401 next request; other sign-in 200 | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-02 | B | — | — | — | ➖ no form |
| I-SES-03 | C | — | — | — | ➖ no form |
| I-SES-04 | D | — | — | — | ➖ no form |
| I-SES-05 | E | — | — | — | ➖ no unique fields |
| I-SES-06 | F | Double click Confirm revoke | Exactly one DELETE | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-07 | G | Stub a 500 on revoke, others, everywhere | Error toast; nothing claims success; dialog and rows kept | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-08 | H | A user whose role lacks the session permissions | 403 on list, revoke, others, all; the signed-in browser is refused next request | [access.spec.ts](../../web/e2e/tests/identity/sessions/access.spec.ts) | ✅ |
| I-SES-09 | I | Another user's session id | 404; absent from the list; "others" never reaches it (cross-tenant: no second-tenant identity sign-in exists in the harness) | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-10 | J | Reload while Revoke armed; Back after Sign out everywhere | Disarmed, nothing written; Back writes nothing and stays signed out | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-11 | K | Keyboard revoke, cancel, dialog; axe on list, armed, dialog | Completes; focus kept; no violations | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-12 | L | Raw-key scan on list, armed row, dialog, toasts, error | No raw keys | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-13 | A | Cancel on an armed row | No request; session alive | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-14 | A | Sign out other devices | Others 401; this browser survives | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-15 | A | Sign out everywhere (dialog) | Every session incl. this one ends; back on /login | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-16 | A | Revocation takes effect on the next request | Access token and refresh token of the revoked session refused | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-17 | A | DELETE /sessions/others over the API | Spares only the caller | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-18 | C | Malformed and unknown session ids | 400 and 404 | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-19 | F | Double click Sign out other devices | Exactly one DELETE | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-SES-20 | G | Revoke a row another device already revoked (real 404) | Error shown; no success claim | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ✅ |
| I-SES-21 | F | Double click the Sign out everywhere confirm | Exactly one DELETE | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-SES-22 | K | Escape on the Sign out everywhere dialog | Focus returns to the opener | [sessions.spec.ts](../../web/e2e/tests/identity/sessions/sessions.spec.ts) | ❌ [UIX-307](../planning/backlog/14-frontend/UIX-307-identity-wizards-and-dialogs-drop-focus-to-the-page-body.md) |

### Identity › MFA (`I-MFA`)

[Inventory](inventory.md#c27) · specs go in `web/e2e/tests/identity/mfa/` · status: specs written and run green (known bugs on tickets); committed report pending.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-MFA-01 | A | Enrol the authenticator app: Begin setup, scan, verify, reveal and save the backup codes | Saved; hub says protected, 10 codes; API status and the next sign-in agree | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ✅ |
| I-MFA-02 | B | TOTP code empty or short; API bodies empty | Verify & enable disabled, no request; API 400 "Code is required" | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ✅ |
| I-MFA-03 | C | TOTP code with letters and symbols; API non-digit codes | Characters dropped as typed; server 400 | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ✅ |
| I-MFA-04 | D | TOTP code 5/6/8/9 digits | Page takes exactly the tenant digits; server takes 6 to 8, 5 and 9 are a format error | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ✅ |
| I-MFA-05 | E | — | — | — | ➖ one enrolment per method; no unique field |
| I-MFA-06 | F | Double click Begin setup | Exactly one enrolment write | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-07 | G | 500 on Begin setup and Verify; wrong code (real 4xx) | Message shown, values kept, no success; wrong code shown on the field | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ✅ |
| I-MFA-08 | H | Role with only `account:mfa:read:self` | Every MFA write 403 from the browser; Begin setup says so; self-escalation refused | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-09 | I | Another user's passkey ids, factors, step-up challenge, backup codes | 404 on foreign passkeys; B's removal leaves A's factors; A's challenge unusable by B | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-10 | J | Reload mid-enrolment; Back from a setup page | Wizard restarts, no write; hub state kept | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-11 | K | Whole TOTP enrolment with Tab and Enter; axe on hub, wizard steps, dialogs | Completes; dialog traps focus; no violations | [a11y.spec.ts](../../web/e2e/tests/identity/mfa/a11y.spec.ts) | ✅ |
| I-MFA-12 | L | Raw-key scan on hub, wizard, dialogs, toasts, errors | No raw keys | [a11y.spec.ts](../../web/e2e/tests/identity/mfa/a11y.spec.ts) | ✅ |
| I-MFA-13 | A | Register a named passkey with a virtual authenticator, list it, remove it | Registered, listed, removed; API matches | [passkeys.spec.ts](../../web/e2e/tests/identity/mfa/passkeys.spec.ts) | ⬜ skips itself: the stack's WebAuthn RP id (`api.e2e.localhost`) is not a suffix of the identity host; needs `WEBAUTHN_RP_ID=e2e.localhost` |
| I-MFA-14 | A | Enrol by SMS, then remove with a step-up code sent to the phone | Enabled and removed; code read from the server log | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-15 | A | Enrol by email OTP (mail read from an SMTP sink), then remove with a step-up code mailed to the address | Enabled and removed | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-16 | A | Regenerate backup codes; Remove the authenticator | Old codes stop working, new ones work; factor off | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ✅ |
| I-MFA-17 | A | Reset MFA | Every factor and backup code gone; old backup code refused | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-18 | A | Step-up dialog opened by Remove; right code | Session elevated, original request retried once | [stepup.spec.ts](../../web/e2e/tests/identity/mfa/stepup.spec.ts) | ✅ |
| I-MFA-19 | A | Step-up with a backup code; wrong code | Method chosen; wrong code shown in the dialog | [stepup.spec.ts](../../web/e2e/tests/identity/mfa/stepup.spec.ts) | ✅ |
| I-MFA-20 | A | Sign in with a backup code | Works once; count drops; reuse refused | [challenge.spec.ts](../../web/e2e/tests/identity/mfa/challenge.spec.ts) | ✅ |
| I-MFA-21 | A | Trust this device | Next sign-in skips MFA; Trusted Devices lists it; revoke restores the challenge | [challenge.spec.ts](../../web/e2e/tests/identity/mfa/challenge.spec.ts) | ✅ |
| I-MFA-22 | A | GET /mfa/backup-codes/count; POST /mfa/webauthn/auth/finish | Count follows the codes; forged assertion is a 4xx | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-23 | B | Overview before and after enrolling | States protection, method count, backup codes | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-24 | C | SMS: phone formats; code digits | Refused on the field; digits only | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-25 | D | SMS code 3/4/6/10/11 digits | Page 6, server 4 to 10 | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-26 | F | Double click Send code and Verify (SMS) | One write each | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-27 | G | SMS: 500 on send and verify; wrong code | On the field, values kept, no success | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-28 | K | axe on SMS and email pages and the step-up dialog | No violations | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-29 | L | Raw keys on SMS and email pages, errors, step-up dialog | None | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-30 | H | Methods the tenant does not allow | Not offered; server 403 | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-31 | B | Email: empty address, short code; API empty bodies | Buttons disabled; 400 "Email is required" | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-32 | F | Double click Verify & enable (TOTP) | One write | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-33 | F | Double click Regenerate | One write | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-34 | F | Double click Remove (TOTP) | One write | [totp.spec.ts](../../web/e2e/tests/identity/mfa/totp.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-35 | G | 500 on Regenerate, Remove, Reset | Message, nothing changed | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-36 | F | Double click Reset MFA | One write | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-37 | G | Wrong backup code at sign-in | Message, no sign-in | [challenge.spec.ts](../../web/e2e/tests/identity/mfa/challenge.spec.ts) | ✅ |
| I-MFA-38 | I | Trusted device in another browser | Not trusted | [challenge.spec.ts](../../web/e2e/tests/identity/mfa/challenge.spec.ts) | ✅ |
| I-MFA-39 | A | Cancel the step-up dialog | Nothing verified or removed | [stepup.spec.ts](../../web/e2e/tests/identity/mfa/stepup.spec.ts) | ✅ |
| I-MFA-40 | D | Step-up code length; wrong full code | Full length needed; refused with a message | [stepup.spec.ts](../../web/e2e/tests/identity/mfa/stepup.spec.ts) | ✅ |
| I-MFA-41 | A | First factor at acr=1; further factor and removals | First needs no step-up; others 403 `step_up_required` | [stepup.spec.ts](../../web/e2e/tests/identity/mfa/stepup.spec.ts) | ✅ |
| I-MFA-42 | A | Passkey registration API | Options returned; forged attestation 4xx | [passkeys.spec.ts](../../web/e2e/tests/identity/mfa/passkeys.spec.ts) | ✅ |
| I-MFA-43 | G | Status cannot load | Error text, never "not protected" | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-44 | I | Sign-in challenge of A with B's code or backup code | Refused; B's code unspent | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-45 | I | Other tenant's user | 404 on the admin reset route; no foreign factors listed | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-46 | J | Back and reload after enrolling | Manage view, no write, codes not shown again | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |
| I-MFA-47 | K | Manage page, Remove, Reset and step-up dialogs | axe clean; Escape closes | [a11y.spec.ts](../../web/e2e/tests/identity/mfa/a11y.spec.ts) | ✅ |
| I-MFA-48 | K | Passkeys page | axe clean | [a11y.spec.ts](../../web/e2e/tests/identity/mfa/a11y.spec.ts) | ✅ |
| I-MFA-49 | F | Double click Send code and Verify (email) | One write each | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-50 | G | Email: 500 on send and verify | On the field, values kept | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-51 | F | Double click Remove (SMS) | One write | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-52 | F | Double click Remove (email OTP) | One write | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-53 | F | Double click Verify in the step-up dialog | One write | [stepup.spec.ts](../../web/e2e/tests/identity/mfa/stepup.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-54 | F | Double click Register passkey | One write | [passkeys.spec.ts](../../web/e2e/tests/identity/mfa/passkeys.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-MFA-55 | G | Cancelled ceremony; 500 on register begin | Messages; page usable | [passkeys.spec.ts](../../web/e2e/tests/identity/mfa/passkeys.spec.ts) | ✅ |
| I-MFA-56 | K | Focus after a wizard step change | Focus kept | [a11y.spec.ts](../../web/e2e/tests/identity/mfa/a11y.spec.ts) | ❌ [UIX-307](../planning/backlog/14-frontend/UIX-307-identity-wizards-and-dialogs-drop-focus-to-the-page-body.md) |
| I-MFA-57 | K | Escape closes a dialog | Focus returns to the opener | [a11y.spec.ts](../../web/e2e/tests/identity/mfa/a11y.spec.ts) | ❌ [UIX-307](../planning/backlog/14-frontend/UIX-307-identity-wizards-and-dialogs-drop-focus-to-the-page-body.md) |
| I-MFA-58 | I | Pending SMS or email enrolment of another user | Cannot be confirmed with the right code | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-59 | G | Passkey assertion for an account with no passkey | 4xx, not 500 | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ❌ [AUN-029](../planning/backlog/03-authn-mfa-sessions/AUN-029-starting-a-passkey-assertion-for-an-account-with-no-passkey-answers-50.md) |
| I-MFA-60 | B | SMS: empty phone, short code; API empty bodies | Disabled buttons; 400 "Phone is required" | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-61 | C | Email: formats; wrong code | Refused, no mail sent | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-62 | D | Email 254/255 characters; code 3/4/10/11 | 254 accepted, 255 refused | [sms-email.spec.ts](../../web/e2e/tests/identity/mfa/sms-email.spec.ts) | ✅ |
| I-MFA-63 | A | Cancel in the Reset dialog | Nothing sent | [hub.spec.ts](../../web/e2e/tests/identity/mfa/hub.spec.ts) | ✅ |

### Identity › Account and profile (`I-ACC`)

[Inventory](inventory.md#c28) · specs go in `web/e2e/tests/identity/account/` · status: specs written and run green (known bugs on tickets); committed report pending.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-ACC-01 | A | Add a profile with every field; Back after the create | Saved as entered, listed, no second write | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-02 | B | Profile first name empty or whitespace-only | Inline error, aria-invalid, no request | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-03 | C | Avatar URL with a non-http scheme | Inline message, no request | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-04 | D | Profile names 99/100/101, avatar URL 1000/1001, unicode | Limits shown on the field, no request over the limit | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-05 | E | Profile: no unique field | Username and email uniqueness are cases 29 and 19 | — | ➖ profiles have no unique field; see I-ACC-29 and I-ACC-19 |
| I-ACC-06 | F | Double click Create profile and Save changes | One POST, one PUT | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-07 | G | 500 on create, edit, set default, delete; a real 404 on delete | Message shown, values kept, no success claimed | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-08 | H | Signed out: every profile endpoint and page | Pages go to sign-in, endpoints 401/403 | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-09 | I | Another user's profile on read, edit, set default, picture, delete | 404 for all, absent from the list | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ❌ [IDP-044](../planning/backlog/06-idp-users-privacy/IDP-044-another-user-s-profile-answers-403-profile-does-not-belong-to-user-whi.md) |
| I-ACC-10 | J | Reload on a dirty profile form | The browser asks first, nothing written | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ❌ [UIX-315](../planning/backlog/14-frontend/UIX-315-no-identity-form-asks-before-a-reload-or-navigation-discards-unsaved-c.md) |
| I-ACC-11 | K | Add and delete a profile keyboard-only; axe on list, form, errors, dialog | Completes; no violations | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-12 | L | Raw-key scan on profile list, form, errors, toasts, not-found | No raw keys | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-13 | A | Edit a profile: only the changed field is sent; a stored name cannot be blanked; reload drops the edit | Saved, rest survives | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-14 | A | Set as default; the default profile offers Edit only | One default, badge moves | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-15 | A | Delete a profile: Cancel keeps it, Delete removes only it | Confirmed, API matches | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-16 | A | Avatar upload | Stored and served as an image | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-17 | A | Avatar remove | Stored image deleted | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ❌ [UIX-312](../planning/backlog/14-frontend/UIX-312-remove-then-save-on-a-profile-with-an-uploaded-avatar-sends-nothing-an.md) |
| I-ACC-18 | C | Unsupported avatar file type | Refused on the page, no upload | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-19 | B | Change email: required, format (a@b inline, text no request), 254-char limit, wrong password, in use (any case), code rules, wrong code | Messages on the fields, no request for client errors | [email.spec.ts](../../web/e2e/tests/identity/account/email.spec.ts) | ✅ |
| I-ACC-20 | D | Names 100 characters and a 1000-character URL saved by the server | Accepted and stored | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ✅ |
| I-ACC-21 | D | 100 emoji in First name | Accepted like the server does | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ❌ [UIX-311](../planning/backlog/14-frontend/UIX-311-profile-name-limits-are-counted-in-utf-16-units-by-the-form-and-in-cha.md) |
| I-ACC-22 | F | Change email: double click once, one mail; 500 on send and on confirm; another user cannot use the code; reload; keyboard; axe; raw keys | One request, errors shown, isolation holds | [email.spec.ts](../../web/e2e/tests/identity/account/email.spec.ts) | ✅ |
| I-ACC-23 | G | Reset link from change password: sent to the account address; 500 shown; axe; raw keys | Mail received, error shown | [email.spec.ts](../../web/e2e/tests/identity/account/email.spec.ts) | ✅ |
| I-ACC-24 | A | Verify a phone: send, wrong code, throttled resend, confirm by keyboard, number taken by another account, 500, reload; axe; raw keys | Verified in the API; the other account refused | [phone.spec.ts](../../web/e2e/tests/identity/account/phone.spec.ts) | ✅ |
| I-ACC-25 | F | Double click Send code and Send password reset link | One request each | [phone.spec.ts](../../web/e2e/tests/identity/account/phone.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-ACC-26 | C | Avatar URL that is not a URL at all | The form's own inline message | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ❌ [UIX-310](../planning/backlog/14-frontend/UIX-310-the-avatar-url-and-email-inputs-are-type-url-type-email-inside-a-valid.md) |
| I-ACC-27 | F | Double click the delete-profile confirmation | One DELETE | [profiles.spec.ts](../../web/e2e/tests/identity/account/profiles.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-ACC-28 | A | Change username; the new name signs in, the old one does not | Saved, side effects hold | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ✅ |
| I-ACC-29 | B | Username: required, 3 and 50 limits, wrong password, taken (also other capitals) | Messages on the fields, no request for client errors | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ✅ |
| I-ACC-30 | C | Username characters the server refuses | The reason on the field, value kept | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ❌ [UIX-313](../planning/backlog/14-frontend/UIX-313-change-username-shows-validation-failed-instead-of-the-reason-the-serv.md) |
| I-ACC-31 | D | Username 3 and 50 saved by the server; double click one PUT; 500 shown | Accepted, exactly one write, values kept | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ✅ |
| I-ACC-32 | J | Reload on a dirty username form | The browser asks first, nothing written | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ❌ [UIX-315](../planning/backlog/14-frontend/UIX-315-no-identity-form-asks-before-a-reload-or-navigation-discards-unsaved-c.md) |
| I-ACC-33 | K | Change the username keyboard-only; axe on the error state; raw keys | Completes; no violations | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ✅ |
| I-ACC-34 | A | Change password; new signs in, old does not, other sessions end | Saved, other session answers 401 | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ✅ |
| I-ACC-35 | B | Password: required, mismatch, same as current, short, wrong current | Messages on the fields, no request for client errors | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ✅ |
| I-ACC-36 | D | Password min-1/min/max/max+1 from the tenant policy; CJK counted in characters | Client and server agree | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ✅ |
| I-ACC-37 | F | Password: double click one PUT; 500 on the new password field; axe; raw keys | One write, error shown, values kept | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ✅ |
| I-ACC-38 | A | Change email: code to the new address, confirm moves the account, old address told, code single-use | Saved, side effects hold | [email.spec.ts](../../web/e2e/tests/identity/account/email.spec.ts) | ✅ |
| I-ACC-39 | H | Signed out the security pages and write endpoints refuse; hub offers three changes; axe; raw keys | Refused; no violations | [security.spec.ts](../../web/e2e/tests/identity/account/security.spec.ts) | ✅ |
| I-ACC-60 | A | the list shows each trusted device, this one badged; the API matches | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-61 | A | the empty state when nothing is trusted | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-62 | A | revoking a device asks first, removes it, and the next sign-in asks for the second factor | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-63 | A | a trusted device skips the second factor until it is revoked | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-64 | B, C, D, E | Trusted devices: no form, no bounded field, nothing unique | — | — | ➖ N/A: buttons with a confirmation only |
| I-ACC-65 | F | a double click on "Confirm revoke" sends one DELETE | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-66 | G | a 500 on revoke shows the message, keeps the device and claims no success | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-67 | G | a real 404 (the device is already gone) is reported, not claimed as success | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-68 | H | signed out, the page sends to sign-in and the API answers 401 | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-69 | I | another user cannot revoke or see this user's device | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-70 | J | a reload keeps the list; Back after a revoke writes nothing | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-71 | K | revoke from the keyboard; axe on the list and on the confirmation | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-72 | L | no raw translation key on the list, the confirmation, the toast or the empty state | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ✅ |
| I-ACC-73 | K | the "This device" badge meets the contrast minimum | see the test title | [devices.spec.ts](../../web/e2e/tests/identity/account/devices.spec.ts) | ❌ [UIX-316](../planning/backlog/14-frontend/UIX-316-the-this-device-badge-on-trusted-devices-fails-the-aa-contrast-minimum.md) |
| I-ACC-80 | A | a timezone is saved, confirmed, stored and shown again after a reload | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-81 | A | the language is saved and shown again after a reload | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ❌ [UIX-314](../planning/backlog/14-frontend/UIX-314-the-preferences-language-is-never-saved-the-form-sends-language-the-ap.md) |
| I-ACC-82 | A | Cancel puts the saved values back; Save and Cancel are off while nothing changed | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-83 | A | the API upserts, returns what was saved, and DELETE clears it | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-84 | B | every field is optional; an empty form cannot be submitted | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-85 | C, D | server limits, in runes: timezone 0–50, language and locale 2–10, blanks refused | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-86 | C | a whitespace-only value is refused by the server | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ❌ [IDP-045](../planning/backlog/06-idp-users-privacy/IDP-045-self-service-settings-and-consent-accept-whitespace-only-values-timezo.md) |
| I-ACC-87 | F | a double click on Save sends one POST | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-ACC-88 | G | a 500 shows the message and keeps the choice; a real 400 from the server is shown too | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-89 | H | signed out, the page sends to sign-in and /user-settings answers 401 | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-90 | I | preferences are per user: another user sees none and cannot change or delete them | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-91 | J | a dirty form is not lost silently by a reload | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ❌ [UIX-315](../planning/backlog/14-frontend/UIX-315-no-identity-form-asks-before-a-reload-or-navigation-discards-unsaved-c.md) |
| I-ACC-92 | K | choose and save from the keyboard; axe on the form and after saving | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-93 | L | no raw translation key on the form, the toast or the error state | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ✅ |
| I-ACC-94 | K | the open timezone list passes axe | see the test title | [settings.spec.ts](../../web/e2e/tests/identity/account/settings.spec.ts) | ❌ [UIX-317](../planning/backlog/14-frontend/UIX-317-an-open-select-list-leaves-the-page-shell-aria-hidden-with-focusable-c.md) |
| I-ACC-95 | E | Preferences: unique fields | — | — | ➖ N/A: one row per user, no unique value |
| I-ACC-100 | A | the list shows the built-in sign-in account, with no way to disconnect it | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-100a | B, C, D | Linked identities: required, format and length rules | — | — | ➖ N/A: no form; the provider is chosen from a list |
| I-ACC-101 | A | connect → provider → back with a code: the account is connected and the code leaves the URL | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-102 | A | disconnecting removes the account from the list | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-103 | A | coming back from the provider with an error shows it and links nothing | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-104 | A | the "only connected account" warning shows for a single external account | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-105 | E | a provider that is already connected is not offered again | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-106 | F | a double click on Disconnect sends one DELETE | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-ACC-107 | G | a 500 on start, callback and disconnect each shows a message and claims nothing | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-108 | H | signed out, the page sends to sign-in and every identity call answers 401 | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-109 | I | another user cannot unlink this user's identity or see it | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-110 | J | reloading after the return does not replay the code; Back writes nothing | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-111 | K | add an account from the keyboard; axe on the list and the dialog | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-112 | L | no raw translation key on the list, the dialog states, the warning or the toasts | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-113 | A | the API refuses to unlink the built-in account and rejects empty link requests | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-114 | F | a double click on Connect sends one link/start | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ✅ |
| I-ACC-115 | K | closing the dialog with Escape returns the focus to "Add account" | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ❌ [UIX-307](../planning/backlog/14-frontend/UIX-307-identity-wizards-and-dialogs-drop-focus-to-the-page-body.md) |
| I-ACC-116 | G | an unknown or used link state is a client error, not a 401 | see the test title | [identities.spec.ts](../../web/e2e/tests/identity/account/identities.spec.ts) | ❌ [AUN-030](../planning/backlog/03-authn-mfa-sessions/AUN-030-the-identity-link-callback-answers-401-for-an-unknown-or-used-state-an.md) |
| I-ACC-120 | A | requesting an export gives the person their data to download | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-121 | A | the export holds this account's own data | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-122 | A | the consent ledger shows what was given and when; Withdraw records the withdrawal | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-123 | A | with no consent given the page says so | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-124 | A | "Delete my account" on the data page leads to the deletion page and writes nothing | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-125 | A | /account redirects to the profile; each sidebar entry opens its page | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-126 | A | sign out ends the session; Back and the API no longer get in | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-127 | B, C | POST /account/consent needs a consent type (one of three) and a policy version | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-128 | D | policy_version 1 and 50 characters are saved, 51 and 0 are refused | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-129 | D | policy_version is counted in characters, not bytes: 50 multi-byte characters fit | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ❌ [IDP-047](../planning/backlog/06-idp-users-privacy/IDP-047-post-account-consent-measures-policy-version-in-bytes-26-accented-lett.md) |
| I-ACC-130 | E | recording the same consent twice is answered, not a 500 | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ❌ [IDP-048](../planning/backlog/06-idp-users-privacy/IDP-048-post-account-consent-answers-500-when-the-same-consent-type-and-versio.md) |
| I-ACC-130a | B, C (UI) | Data page: no form | — | — | ➖ N/A: buttons only; the API's rules are I-ACC-127 |
| I-ACC-131 | F | a double click on Withdraw sends one POST | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |
| I-ACC-132 | G | a 500 on Withdraw and on Request export shows a message and claims nothing; a real 400 too | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-133 | G | a failing sign-out (500) still leaves the account area for the sign-in page | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-134 | H | signed out, /account/data sends to sign-in and the account endpoints answer 401 | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-135 | I | another user's ledger and export are separate: withdrawing there does not touch this one | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-136 | J | a reload keeps the consent state; Back after a withdrawal writes nothing | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-137 | K | withdraw and export from the keyboard; axe on every state of the page | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-138 | L | no raw translation key on the page, its states, the toasts or the sidebar | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ✅ |
| I-ACC-139 | D | a whitespace-only policy_version is refused | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ❌ [IDP-045](../planning/backlog/06-idp-users-privacy/IDP-045-self-service-settings-and-consent-accept-whitespace-only-values-timezo.md) |
| I-ACC-140 | K | a withdrawn consent row has no button without a name | see the test title | [data.spec.ts](../../web/e2e/tests/identity/account/data.spec.ts) | ❌ [UIX-318](../planning/backlog/14-frontend/UIX-318-a-withdrawn-consent-renders-an-icon-only-button-with-no-accessible-nam.md) |
| I-ACC-150 | A | GET returns the default profile; PUT changes it and the change shows | see the test title | [backend.spec.ts](../../web/e2e/tests/identity/account/backend.spec.ts) | ✅ |
| I-ACC-151 | B, D | first_name is required and counted in characters (1–100) | see the test title | [backend.spec.ts](../../web/e2e/tests/identity/account/backend.spec.ts) | ✅ |
| I-ACC-152 | A | DELETE removes the default profile | see the test title | [backend.spec.ts](../../web/e2e/tests/identity/account/backend.spec.ts) | ✅ |
| I-ACC-153 | I | each user reads, changes and deletes only their own default profile | see the test title | [backend.spec.ts](../../web/e2e/tests/identity/account/backend.spec.ts) | ✅ |
| I-ACC-154 | H | signed out, /profile answers 401 | see the test title | [backend.spec.ts](../../web/e2e/tests/identity/account/backend.spec.ts) | ✅ |

### Identity › Consent and grants (`I-CON`)

[Inventory](inventory.md#c29) · specs go in `web/e2e/tests/identity/consent/` · status: specs written and run green (known bugs on tickets); committed report pending. Existing coverage: protocol.spec.ts (consent screen).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-CON-01 | A | Allow on the consent screen, app listed on /oauth/grants, Revoke, next authorize asks again | Code issued; grant listed; toast "Access revoked"; consent asked again | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-02 | B | Device user code empty or whitespace-only | Prompt shown; no lookup request | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-03 | C | Unknown code; lower-case typing; padded real code | Refused with an alert; typing upper-cased; padding trimmed | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-04 | D | Device code of 1, 100, 300 characters, unicode, markup, quotes | Refused cleanly, never a 5xx | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-05 | E | — | — | — | ➖ no unique fields |
| I-CON-06 | F | Double click Allow on the consent screen | Exactly one POST /oauth/consent | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-07 | G | 500 on Allow (values kept, way back to the app offered) | Reason shown; nothing granted; no redirect | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-08 | H | Grants are self-service: a read-only role manages its own; signed-out requests | 200 for own grants; 404 for a foreign uuid; 401 signed out | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-09 | I | Second user reads/decides the first user's challenge, lists/revokes the first user's grant | 403/404 with no data; empty list; 404 on revoke; grant intact | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-10 | J | Reload on the pending consent; Back after Allow | Challenge kept; one decision only; Back never decides | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-11 | K | Allow and Revoke by keyboard; axe on grants (empty, one app) and consent | Completes; focus kept; no violations | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-12 | L | Raw-key scan on consent, grants empty, submit error, unavailable and grants error | No raw keys | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-13 | F | Double click Revoke on /oauth/grants | Exactly one DELETE | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-14 | F | Double click Approve on the device review | Exactly one POST /oauth/device | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-15 | F | Double click Approve on /ciba | Exactly one POST /oauth/ciba/approve | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-16 | G | 500 on Revoke | Reason in a toast; app stays listed; button re-enabled | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-17 | G | 500 on the grants list | Alert shown, not the empty state | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-18 | G | 500 on device lookup and on approve | Reason shown; code kept; no success; request still pending | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-19 | G | 500 on CIBA approve | Reason shown; still decidable; request pending | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-20 | I | Another user opens or decides a CIBA request | Alert, buttons disabled; 400 "auth_req_id not found" (no oracle); still pending for the owner | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-21 | J | Reload on the CIBA request | Request kept; no write | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-22 | J | Reload on the device review and on the typed entry form | Review kept, nothing decided; typed code not persisted | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-23 | K | Device flow by keyboard; axe on entry, error, review, approved | Completes; no violations | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-24 | K | CIBA approve by keyboard; axe on missing, request, approved | Completes; no violations | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-25 | A | Deny on the consent screen | Callback carries access_denied and no code; no grant | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-26 | A | "Not you?" | Signed out; sign-in form shown | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-27 | A | Decide a consent challenge twice | Replay refused; the page shows "Consent unavailable" | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-28 | A | Revoke a grant, then refresh with its refresh token | invalid_grant | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-29 | A | Revoke one of two apps | The other stays listed, also after reload | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-30 | A | No grants | "No connected applications." | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-31 | A | Links on the consent screen of an operator-registered client | Website only (its domain, noopener); no Privacy or Terms | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-32 | K | axe on the consent error state | No violations (footer excluded) | [consent.spec.ts](../../web/e2e/tests/identity/consent/consent.spec.ts) | ✅ |
| I-CON-33 | L | Raw-key scan on device entry, errors, review, denied | No raw keys | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-34 | A | Review then Approve a device code; poll | pending before approval; tokens after; Continue goes to /login-success | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-35 | A | Deny a device code; poll | Page "Device denied"; poll answers access_denied with HTTP 400 | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ❌ [OAU-044](../planning/backlog/02-oauth-oidc-flows/OAU-044-unauthorized-client-is-answered-with-http-401-rfc-6749-5-2-gives-it-40.md) |
| I-CON-36 | A | Poll twice inside the interval; another client's code | authorization_pending then slow_down; invalid_grant for a foreign or unknown code | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-37 | A | "Use a different code" | Back to entry; nothing decided | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-38 | A | Approve or deny an approved code again | Refused (4xx); the page shows an alert | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-39 | I | Another user decides or looks up a code already approved | Refused; token still the first user's | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-40 | L | Raw-key scan on CIBA missing, request, denied, no longer pending | No raw keys | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-41 | A | Approve a CIBA request and poll | pending, then tokens | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-42 | A | Deny a CIBA request | Page "Request denied"; poll answers 400 access_denied | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-43 | A | Missing, unknown and decided request ids | Alert; buttons disabled; re-decision refused | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-44 | A | Binding message in the URL vs the server's record | Only the server's message is shown | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |
| I-CON-45 | H | Signed-out visit to /device | Redirect to the sign-in | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ✅ |
| I-CON-46 | C | Refused device code wording | The page's own "not valid or has expired" copy | [device.spec.ts](../../web/e2e/tests/identity/consent/device.spec.ts) | ❌ [UIX-319](../planning/backlog/14-frontend/UIX-319-the-device-page-shows-the-server-s-protocol-phrase-instead-of-its-own.md) |
| I-CON-47 | H | Signed-out visit to /ciba | Redirect to the sign-in | [ciba.spec.ts](../../web/e2e/tests/identity/consent/ciba.spec.ts) | ✅ |

### Identity › Logout (`I-OUT`)

[Inventory](inventory.md#c30) · specs in [`web/e2e/tests/identity/logout/`](../../web/e2e/tests/identity/logout/) · 15 cases: 12 ✅, 3 ❌ on 3 tickets (run 2026-12-23, [report](reports/2026-12-23-e/summary.md)).

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-OUT-01 | A | the account page's Sign out ends the session | the cookie is gone, the API says 401, Back does not bring it back | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-02 | A | RP-initiated logout with an ID-token hint ends the session with no question and returns to the relying party with its state | As stated | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-03 | A | without a hint the page asks first | names the app, and Sign out then lands on the relying party | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-04 | A | Stay signed in keeps the session and leaves for the home page | As stated | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-05 | A | signed out already | the logout is idempotent and ends on the signed-out page with the client kept, without an error, on every alias | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-06 | F | a double click on Sign out sends one end_session navigation | As stated | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-07 | G | the server failing the logout leaves the user with a page that explains it | not raw JSON | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-08 | H | a post-logout address the client did not register is never followed | with or without a hint | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-09 | H | a hint that is garbled | or another client's, ends nothing and redirects nowhere | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-10 | I | a logout aimed at another tenant's host does not end this tenant's session | As stated | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ❌ [MTN-023](../planning/backlog/13-multi-tenancy/MTN-023-end-session-honours-another-tenants-id-token-hint.md) |
| I-OUT-11 | J | reload on the confirmation keeps asking; Back after signing out does not restore the session | As stated | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-12 | K | the confirmation is keyboard-only; axe on it and on the refused landing | As stated | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-13 | L | the refused landing shows no raw key or injected text | for any error value | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-15 | H | the app sign-out is a POST with the session and the CSRF header; the same POST without the header does not end it | As stated | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ✅ |
| I-OUT-16 | A | the person who just signed out sees the signed-out page | with "Sign in again" and the client kept | [logout.spec.ts](../../web/e2e/tests/identity/logout/logout.spec.ts) | ❌ [UIX-251](../planning/backlog/14-frontend/UIX-251-logout-landing-page-unreachable-for-the-signed-out-user.md) |
| I-OUT-91 | B | — | — | — | ➖ no form |
| I-OUT-92 | C | — | — | — | ➖ no form |
| I-OUT-93 | D | — | — | — | ➖ no form |
| I-OUT-94 | E | — | — | — | ➖ no unique fields |

### Identity › Account deletion (`I-DEL`)

[Inventory](inventory.md#c31) · specs go in `web/e2e/tests/identity/account-deletion/` · status: specs written and run green (known bugs on tickets); committed report pending.

| Case | Taxonomy | Steps | Expected | Spec | Status |
|---|---|---|---|---|---|
| I-DEL-01 | A | Data & privacy → arm → confirm with the password | Account inactive; all sessions revoked; cannot sign in | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-02 | B | Empty password on an account that has one | Refused on the field; nothing deleted (the field is optional by design: no client rule) | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-03 | C | — | — | — | ➖ no format rules |
| I-DEL-04 | D | — | — | — | ➖ no bounded fields |
| I-DEL-05 | E | — | — | — | ➖ no unique fields |
| I-DEL-06 | F | Double click "Yes, delete my account" | Exactly one DELETE | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-07 | G | Stub a 500 | Message shown; password kept; disarmed; account untouched | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-08 | H | No credentials; role without the delete permission; wrong password over the API | 401/403; account untouched | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-09 | I | Delete one account while another exists; restore route with another tenant's user | Bystander untouched; 404 across tenants | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-10 | J | Reload while armed; Back after the deletion | Disarmed, nothing written; Back writes nothing | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-11 | K | Keyboard-only flow; axe on page and armed state | Completes; focus kept; no violations | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-12 | L | Raw-key scan on every state | No raw keys | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-13 | G | Wrong password (real 401) | Error on the field; values kept; sessions alive | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-14 | A | Admin restore of a pending deletion; admin activation refused | 409 while pending; restore re-enables sign-in; old sessions stay revoked | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-16 | B | Cancel link without a token; made-up token | Invalid-link page, no request; click gives 400, nothing claimed | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-17 | C | Unknown, empty, oversized cancel tokens over the API | One generic 400 for unknown tokens; empty and >256 are validation 400 | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-18 | A | The scheduled confirmation after the deletion | Stays on screen with the erase date | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ❌ [UIX-309](../planning/backlog/14-frontend/UIX-309-after-a-self-service-deletion-the-scheduled-for-deletion-page-flashes.md) |
| I-DEL-19 | K/L | Scheduled page by address: dated, undated, erased | Renders; accessible; no raw keys | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ✅ |
| I-DEL-20 | F | Double click "Cancel the deletion" | Exactly one POST | [delete.spec.ts](../../web/e2e/tests/identity/account-deletion/delete.spec.ts) | ❌ [UIX-306](../planning/backlog/14-frontend/UIX-306-the-identity-app-s-mfa-buttons-accept-a-second-click-while-the-first-r.md) |

### Protocol › Public OAuth/OIDC endpoints (`P-OAU`)

[Inventory §32](inventory.md#c32) · specs go in `web/e2e/tests/identity/protocol/` (browser legs) and the Go e2e tier for pure API contracts · each endpoint is tested for: the success shape, every documented error (`error`/`error_description`, never the generic envelope), `Cache-Control: no-store` where required, client authentication methods, DPoP where supported, and replay (codes, refresh tokens, `jti`). Existing coverage: protocol.spec.ts (authorize + PKCE S256, `prompt=login`, `max_age`, `acr_values`, consent, logout), state-tamper.spec.ts, social-mfa.spec.ts.

| Case | Endpoint | Status |
|---|---|---|
| P-OAU-01 | Discovery (`/.well-known/openid-configuration`): required members, issuer shape, S256 only, request(_uri) unsupported | ✅ |
| P-OAU-02 | JWKS: RSA public keys only, kid unique, no private members, cacheable | ✅ |
| P-OAU-03 | Authorize: code + state on the registered redirect_uri, no-store | ✅ |
| P-OAU-04 | PAR: push, authorize by reference, one-time reference, pushed parameters win | ✅ |
| P-OAU-05 | Token: authorization_code success shape, ID token claims | ✅ |
| P-OAU-06 | Token: refresh_token rotation, spent token refused | ✅ |
| P-OAU-07 | Token: client_credentials success, no refresh/ID token | ✅ |
| P-OAU-08 | Device authorization + device_code: pending, slow_down, approve | ✅ |
| P-OAU-09 | Token exchange: success shape | ✅ |
| P-OAU-10 | CIBA (poll): request, pending, approve | ✅ |
| P-OAU-11 | UserInfo (GET and POST): claims for the scope, sub matches the ID token | ✅ |
| P-OAU-12 | Introspection: RFC 7662 members, `{active:false}` for anything invalid | ✅ |
| P-OAU-13 | Revocation: access token ends, empty 200, idempotent | ✅ |
| P-OAU-14 | End session (GET): hint, registered redirect + state, session ended on the next request | ✅ |
| P-OAU-15 | Discovery: OAuth AS metadata (RFC 8414) agrees with the OIDC document | ✅ |
| P-OAU-16 | Discovery: every advertised endpoint is served, with its method | ✅ |
| P-OAU-17 | Discovery: advertised grants and client auth methods match the token endpoint (unadvertised grants → unsupported_grant_type) | ✅ |
| P-OAU-18 | Discovery: issuer equals the `iss` of minted tokens | ✅ |
| P-OAU-19 | JWKS: verifies ID and access token signatures; at_hash | ✅ |
| P-OAU-20 | Discovery/JWKS: GET only | ✅ |
| P-OAU-21 | Authorize: redirect_uri matched exactly (16 variants, never redirected) | ✅ |
| P-OAU-22 | Authorize: PKCE required, S256 only, challenge 42/43/128/129 | ✅ |
| P-OAU-23 | Authorize: request / request_uri refused | ✅ |
| P-OAU-24 | Authorize: parameter validation (B, C, D) | ✅ |
| P-OAU-25 | Authorize: invalid_scope to the redirect_uri | ✅ |
| P-OAU-26 | Authorize: prompt, max_age, acr_values | ✅ |
| P-OAU-27 | Authorize: consent challenge, prompt=none → consent_required | ✅ |
| P-OAU-28 | Authorize/login: cross-tenant user and forged bearer (I) | ✅ |
| P-OAU-29 | Authorize error page in the browser: readable, no raw keys (L), keyboard (K) | ✅ |
| P-OAU-30 | Authorize in the browser: code lands on the registered URI, exchangeable once | ✅ |
| P-OAU-31 | Authorize error page: axe (K) | ✅ |
| P-OAU-32 | Token: client authentication methods (basic, post, none) and failures | ✅ |
| P-OAU-33 | Token: private_key_jwt and client_secret_jwt, assertion refusals, jti replay | ✅ |
| P-OAU-34 | Token: PKCE verifier checks | ✅ |
| P-OAU-35 | Token: redirect_uri matched exactly | ✅ |
| P-OAU-36 | Token: code replay (F) → invalid_grant, issued tokens revoked | ✅ |
| P-OAU-37 | Token: simultaneous exchange of one code (F) | ✅ |
| P-OAU-38 | Token: code bound to client and user (H/I) | ✅ |
| P-OAU-39 | Token: request errors, unsupported_grant_type, over-long input (B, C, D), method | ✅ |
| P-OAU-40 | Refresh: reuse grace interval, then family revocation | ✅ |
| P-OAU-41 | Refresh: simultaneous refreshes (F) | ✅ |
| P-OAU-42 | Refresh: scope narrowing only | ✅ |
| P-OAU-43 | Refresh: bound to client and active user (H/I) | ✅ |
| P-OAU-44 | Refresh: request errors | ✅ |
| P-OAU-45 | client_credentials: scope allowlist, introspection | ✅ |
| P-OAU-46 | client_credentials: authentication mandatory | ✅ |
| P-OAU-47 | client_credentials: registered grants; machine token is no session | ✅ |
| P-OAU-48 | Token: `unauthorized_client` answered 400 | ❌ [OAU-044] |
| P-OAU-49 | Device: approved code redeems once, for the approving user | ✅ |
| P-OAU-50 | Device: deny → access_denied | ✅ |
| P-OAU-51 | Device: authentication, grant, scope, wrong codes | ✅ |
| P-OAU-52 | Device: access_denied status 400 | ❌ [OAU-044] |
| P-OAU-53 | CIBA: approved request redeems once | ✅ |
| P-OAU-54 | CIBA: deny, unknown user, another user cannot approve (I), authentication | ✅ |
| P-OAU-55 | Token exchange: refusals | ✅ |
| P-OAU-56 | Token exchange: another client's subject token (I) | ✅ |
| P-OAU-57 | UserInfo: scope limits claims | ✅ |
| P-OAU-58 | UserInfo: RFC 6750 errors, wrong tokens, methods (H) | ✅ |
| P-OAU-59 | UserInfo: revoked token and suspended user refused on the next request | ✅ |
| P-OAU-60 | Introspection: confidential clients only (H) | ✅ |
| P-OAU-61 | Introspection: suspension shows | ✅ |
| P-OAU-62 | Revocation: refresh token | ✅ |
| P-OAU-63 | Revocation: unknown token 200, other client's token untouched (I), authentication, parameters | ✅ |
| P-OAU-64 | PAR: 201 Created | ❌ [OAU-042] |
| P-OAU-65 | PAR: validation like authorize (B, C, D) | ✅ |
| P-OAU-66 | PAR: client authentication, reference bound to its client (I) | ✅ |
| P-OAU-67 | PAR: public client; authorize parameters cannot override | ✅ |
| P-OAU-68 | PAR: request_uri / request inside a pushed request refused | ❌ [OAU-043] |
| P-OAU-69 | End session: post_logout_redirect_uri exact matching | ✅ |
| P-OAU-70 | End session: invalid / foreign hints end nothing (H/I) | ✅ |
| P-OAU-71 | End session: POST variant | ✅ |
| P-OAU-72 | Back-channel logout: signed logout_token delivered | ✅ |
| P-OAU-73 | Back-channel logout: the OP's own endpoint refuses unsigned tokens | ✅ |
| P-OAU-74 | Token: DPoP required, nonce gate, key-bound token | ✅ |
| P-OAU-75 | Token: DPoP proof checks and replay | ✅ |
