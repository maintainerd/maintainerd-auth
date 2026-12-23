# QA report

Generated 2026-12-23T05:28:30.043Z by `npm run qa:report` (web/e2e). Run status: **passed**.

Outcomes: ✅ pass, ❌ known bug (fails on a filed ticket, `knownBug()`), 💥 unexpected failure, ⚠️ flaky (passed on retry), ❓ a known-bug case that now passes (update the ticket), ⏭️ skipped.

| Area | Cases | ✅ Pass | ❌ Known bug | 💥 Fail | ⚠️ Flaky | ❓ Fixed? | ⏭️ Skipped |
|---|---|---|---|---|---|---|---|
| console/dashboard | 20 | 18 | 2 | 0 | 0 | 0 | 0 |
| console/setup | 47 | 45 | 2 | 0 | 0 | 0 | 0 |
| console/tenant-settings | 45 | 38 | 7 | 0 | 0 | 0 | 0 |
| console/tenants | 99 | 84 | 15 | 0 | 0 | 0 | 0 |
| **Total** | 211 | 185 | 26 | 0 | 0 | 0 | 0 |

## Tickets filed from these cases

- [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) — the server counts the description in bytes, so 200 characters of ü are refused
- [TEN-029](../../../planning/backlog/04-tenancy-clients-setup/TEN-029-tenant-display-name-over-255-answers-500.md) — a tenant display name over 255 characters is answered 500: the DTO has no length rule
- [TEN-030](../../../planning/backlog/04-tenancy-clients-setup/TEN-030-tenant-member-invite-answers-500-without-email-delivery.md) — POST /tenants/{id}/members/invites answers 500 "Failed to invite member" when the tenant and the system tenant have no email config
- [UIX-263](../../../planning/backlog/14-frontend/UIX-263-tenant-create-status-select-is-ignored.md) — the create form offers a Status the server ignores: every tenant is created pending
- [UIX-264](../../../planning/backlog/14-frontend/UIX-264-tenants-status-filter-has-no-pending.md) — the Tenants status filter has no Pending option although every new tenant is pending
- [UIX-265](../../../planning/backlog/14-frontend/UIX-265-tenant-details-header-keeps-old-status.md) — the tenant details header keeps the old status and its old menu after a status change
- [UIX-266](../../../planning/backlog/14-frontend/UIX-266-add-member-search-is-never-sent.md) — the Add Member search is never sent: the list stays the first 20 users of the pool
- [UIX-267](../../../planning/backlog/14-frontend/UIX-267-tenant-member-dialogs-accept-a-second-click.md) — the tenant member dialogs accept a second click while the first request is in flight
- [UIX-268](../../../planning/backlog/14-frontend/UIX-268-add-member-keeps-offering-existing-members.md) — Add Member keeps offering users who are already members: it compares the pool user id with the tenant copy's id
- [UIX-269](../../../planning/backlog/14-frontend/UIX-269-tenant-and-settings-pages-offer-actions-the-role-cannot-perform.md) — the Tenants row menu, the details header and the Members tab offer write actions to a tenant:read-only role (the UIX-233 class)
- [UIX-270](../../../planning/backlog/14-frontend/UIX-270-settings-number-inputs-reset-an-empty-field-to-1.md) — an emptied number field is put back to 1 at once, so typing 5 after clearing makes 15
- [UIX-253](../../../planning/backlog/14-frontend/UIX-253-settings-forms-lack-the-server-bounds-and-the-whitespace-rule.md) — the settings forms lack the server's upper bounds and the whitespace rule: the server's 400 comes back as a toast
- [UIX-254](../../../planning/backlog/14-frontend/UIX-254-settings-panels-drop-unsaved-edits-without-a-prompt.md) — the settings panels have no unsaved-changes guard: a reload or a tab switch drops the edit silently
- [UIX-255](../../../planning/backlog/14-frontend/UIX-255-dashboard-view-documentation-button-does-nothing.md) — the dashboard's View Documentation button has no handler and does nothing
- [UIX-256](../../../planning/backlog/14-frontend/UIX-256-settings-tab-change-adds-two-history-entries.md) — every tab change on the settings page adds two history entries, so Back needs two presses
- [UIX-257](../../../planning/backlog/14-frontend/UIX-257-settings-general-members-fail-for-an-admin-who-is-not-a-member.md) — Settings › General fails to load the members for an admin who is not a member of the tenant (403), yet offers Add Member and Invite
- [UIX-258](../../../planning/backlog/14-frontend/UIX-258-dashboard-shows-error-states-to-a-role-that-cannot-read-the-cards.md) — the dashboard shows Unavailable tiles and "Failed to load recent activity" to a role without tenant:read and auth_event:read instead of hiding those cards
- [UIX-259](../../../planning/backlog/14-frontend/UIX-259-first-run-wizard-admin-step-always-fails.md) — the first-run wizard sends the email as the username; the server refuses "@" and the admin step can never succeed
- [UIX-260](../../../planning/backlog/14-frontend/UIX-260-setup-form-rules-differ-from-the-servers.md) — the setup forms' rules differ from the server's: the tenant name (2/100, hyphens, reserved), the admin email (255 vs 100) and password (128 vs 100) limits
- [UIX-261](../../../planning/backlog/14-frontend/UIX-261-tenant-form-accepts-whitespace-only-text.md) — the tenant form and the server accept a display name and a description made only of spaces (the TEN-028 class)
- [UIX-262](../../../planning/backlog/14-frontend/UIX-262-tenants-search-requires-the-term-in-name-and-display-name.md) — the Tenants search finds a tenant only when the term is in both its name and its display name (the UIX-237 class)

## console/dashboard

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-DSH-01 | dashboard › C-DSH-01 the four tiles print what GET /dashboard/summary answered, and every section is there | ✅ |  |
| C-DSH-02 | dashboard › C-DSH-02 the summary counts the seeded users and clients (the stack has at least the QA operators and the console clients) | ✅ |  |
| C-DSH-03 | dashboard › C-DSH-03 big numbers are grouped, and the lockout count reads right for 0, 1 and many (plural catalog copy) | ✅ |  |
| C-DSH-04 | dashboard › C-DSH-04 Recent Activity lists the latest five events as the API returned them; View all opens /monitoring?tab=logs | ✅ |  |
| C-DSH-05 | dashboard › C-DSH-05 an admin with two-factor enrolled sees the quiet confirmation, not the prompt | ✅ |  |
| C-DSH-06 | dashboard › C-DSH-06 every shortcut goes where it says; Back returns to the dashboard | ✅ |  |
| C-DSH-07 | dashboard › C-DSH-07 View Documentation does something: it opens the documentation | ❌ | [UIX-255](../../../planning/backlog/14-frontend/UIX-255-dashboard-view-documentation-button-does-nothing.md) |
| C-DSH-08 | dashboard › C-DSH-08 the page reloads without a prompt and keeps its state; the cards load again | ✅ |  |
| C-DSH-20 | read failures (the page has no writes: its server-error cases are its reads) › C-DSH-20 GET /dashboard/summary answers 500 (stubbed): the four tiles read Unavailable, nothing spins forever, the rest of the page works | ✅ |  |
| C-DSH-21 | read failures (the page has no writes: its server-error cases are its reads) › C-DSH-21 the lockout count failing leaves the tile and its plain detail; the events feed failing says so | ✅ |  |
| C-DSH-22 | read failures (the page has no writes: its server-error cases are its reads) › C-DSH-22 the MFA status failing hides the banner instead of guessing; the page still loads | ✅ |  |
| C-DSH-23 | read failures (the page has no writes: its server-error cases are its reads) › C-DSH-23 an empty feed shows its empty state | ✅ |  |
| C-DSH-30 | an admin without two-factor › C-DSH-30 the prompt is shown; Set up MFA opens the identity app's account area in a new tab and leaves the console where it is | ✅ |  |
| C-DSH-40 | permission denied for a lesser role › C-DSH-40 without tenant:read the summary is refused (403 from the browser) and the tiles say Unavailable | ✅ |  |
| C-DSH-41 | permission denied for a lesser role › C-DSH-41 without auth_event:read the lockout count is never requested and no lockout detail is shown | ✅ |  |
| C-DSH-42 | permission denied for a lesser role › C-DSH-42 a role without the dashboard's read permissions is not shown error states for cards it was never meant to see | ❌ | [UIX-258](../../../planning/backlog/14-frontend/UIX-258-dashboard-shows-error-states-to-a-role-that-cannot-read-the-cards.md) |
| C-DSH-43 | permission denied for a lesser role › C-DSH-43 the events feed is refused (403) to a role without auth_event:read | ✅ |  |
| C-DSH-50 | cross-tenant isolation › C-DSH-50 the summary has no tenant selector: another tenant's dashboard is not addressable (404), and the page never asks for one | ✅ |  |
| C-DSH-60 | keyboard and accessibility › C-DSH-60 keyboard only: Tab reaches the shortcuts in order and Enter follows one | ✅ |  |
| C-DSH-61 | keyboard and accessibility › C-DSH-61 axe scan and raw-key check: the loaded dashboard | ✅ |  |

## console/setup

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-SET-01 | tenant step › C-SET-01 happy path: the token, name and display name are sent as entered (token in X-Setup-Token); the wizard moves on to the admin step | ✅ |  |
| C-SET-02 | tenant step › C-SET-02 required fields empty: one message per field, aria-invalid, no request | ✅ |  |
| C-SET-03 | tenant step › C-SET-03 a whitespace-only setup token counts as empty; the tenant name pattern refuses capitals, underscores and spaces | ✅ |  |
| C-SET-04 | tenant step › C-SET-04 the tenant name's own limits: 1 character refused, 2 to 100 accepted by the form | ✅ |  |
| C-SET-05 | tenant step › C-SET-05 the form refuses what the server refuses: a tenant name under 3 characters, with a leading or trailing hyphen, over 63 characters or reserved | ❌ | [UIX-260](../../../planning/backlog/14-frontend/UIX-260-setup-form-rules-differ-from-the-servers.md) |
| C-SET-06 | tenant step › C-SET-06 double click on Create tenant: exactly one POST | ✅ |  |
| C-SET-07 | tenant step › C-SET-07 a 500 on create_tenant (stubbed): error toast, the fields keep their values, the button is usable again, no success toast | ✅ |  |
| C-SET-08 | tenant step › C-SET-08 a real 4xx from the server: a wrong setup token is refused 401 and its message is shown; the form stays | ✅ |  |
| C-SET-09 | tenant step › C-SET-09 a status that says the tenant exists sends the visitor on to the sign-in page; an instance with no setup token asks for none | ✅ |  |
| C-SET-10 | tenant step › C-SET-10 the status failing shows "Setup status unavailable" with Try again (never a blank page); Try again loads the form | ✅ |  |
| C-SET-11 | tenant step › C-SET-11 reload on the half-filled form starts it over with nothing sent; the token typed on this step is not kept in the URL | ✅ |  |
| C-SET-12 | tenant step › C-SET-12 keyboard only: Tab through the token, name and display name; Enter submits | ✅ |  |
| C-SET-13 | tenant step › C-SET-13 axe scan and raw-key check: the empty form and with every error shown | ✅ |  |
| C-SET-20 | admin step › C-SET-20 happy path: create_admin then complete are sent, in that order, and the wizard reloads to the sign-in page | ✅ |  |
| C-SET-21 | admin step › C-SET-21 the admin's username, as the console derives it, is one the server accepts | ❌ | [UIX-259](../../../planning/backlog/14-frontend/UIX-259-first-run-wizard-admin-step-always-fails.md) |
| C-SET-22 | admin step › C-SET-22 required fields empty: one message per field, aria-invalid, no request | ✅ |  |
| C-SET-23 | admin step › C-SET-23 formats: a malformed email, a password without upper/lower/digit/symbol, mismatched confirmation; no request | ✅ |  |
| C-SET-24 | admin step › C-SET-24 the form's own limits: password 7 refused, 8 accepted (with the allowed symbols), 128 accepted, 129 refused; email 255 accepted, 256 refused | ✅ |  |
| C-SET-25 | admin step › C-SET-25 the token field is shown only when the instance asks for one; typed on the tenant step it is reused here | ✅ |  |
| C-SET-26 | admin step › C-SET-26 double click on Complete setup: exactly one create_admin and one complete | ✅ |  |
| C-SET-27 | admin step › C-SET-27 a 500 on create_admin (stubbed): error toast, no complete sent, the values stay, the button is usable again | ✅ |  |
| C-SET-28 | admin step › C-SET-28 a real 4xx from the server: the admin step is refused ("Validation failed") and its message is shown; nothing is created | ✅ |  |
| C-SET-29 | admin step › C-SET-29 keyboard only: Tab to Complete setup and Enter; the axe scan and the raw-key check of the empty and the error states | ✅ |  |
| C-SET-30 | admin step › C-SET-30 a status that says the admin exists, or that no tenant exists yet, sends the visitor away from the admin step | ✅ |  |
| C-SET-40 | after setup › C-SET-40 a valid request to every setup write is refused 409 "setup is complete and locked" and creates nothing | ✅ |  |
| C-SET-41 | after setup › C-SET-41 a missing or wrong setup token is refused 401 on every setup write, before any other check | ✅ |  |
| C-SET-42 | after setup › C-SET-42 the status is public and tells a visitor only where setup stands; it never repeats the token | ✅ |  |
| C-SET-43 | after setup › C-SET-43 the wizard's pages in the browser: a set-up instance sends the visitor to the sign-in page and shows no form | ✅ |  |
| C-SET-44 | the server's rules for the setup requests (crafted) › C-SET-44 create_tenant: names under 3 or over 63 characters, capitals, underscores, hyphen edges, spaces, unicode and reserved names are refused 400 | ✅ |  |
| C-SET-45 | the server's rules for the setup requests (crafted) › C-SET-45 create_tenant: display names of 1 and 101 characters and a description over 200 are refused 400 | ✅ |  |
| C-SET-46 | the server's rules for the setup requests (crafted) › C-SET-46 create_tenant: values on the allowed side of every limit pass validation and meet the lock (409, not 400) | ✅ |  |
| C-SET-47 | the server's rules for the setup requests (crafted) › C-SET-47 create_admin: a username with "@", under 3 or over 50 characters, or with spaces, a malformed or over-long email, and weak or over-long passwords are refused 400 | ✅ |  |
| C-SET-48 | the server's rules for the setup requests (crafted) › C-SET-48 create_admin: values on the allowed side of every limit pass validation and meet the lock (409, not 400) | ✅ |  |
| C-SET-49 | the server's rules for the setup requests (crafted) › C-SET-49 register-control-service: a missing name or display name is refused 400 | ✅ |  |
| C-SET-50 | the server's rules for the setup requests (crafted) › C-SET-50 setup writes are POST-only JSON: other methods and a non-JSON body are refused, nothing changes | ✅ |  |
| C-SET-60 | signed out › C-SET-60 the sign-in page names the console and its one action; Sign in starts an authorization-code request with PKCE and a state | ✅ |  |
| C-SET-61 | signed out › C-SET-61 "/" and "/login" are the same page and never redirect on their own | ✅ |  |
| C-SET-62 | signed out › C-SET-62 the callback shows a short message for each authorization error; the server's description is plain text, never HTML | ✅ |  |
| C-SET-63 | signed out › C-SET-63 a callback with a code but an unknown state, and one with nothing, say the link expired or sign-in did not complete; Try again restarts sign-in | ✅ |  |
| C-SET-64 | signed out › C-SET-64 /logout with no sign-out failure recorded goes to the sign-in page; with one recorded it says so and offers Try again and Continue to sign in | ✅ |  |
| C-SET-65 | signed out › C-SET-65 /no-access and /service-unavailable are static dead ends with an action: Sign in, and Try again | ✅ |  |
| C-SET-66 | signed out › C-SET-66 an address behind the sign-in with no session sends the visitor to the hosted sign-in, never to a blank page | ✅ |  |
| C-SET-67 | signed out › C-SET-67 the bootstrap failing (GET /tenant answers 500, stubbed) shows "Service unavailable", not a blank page; Try again recovers | ✅ |  |
| C-SET-68 | signed out › C-SET-68 keyboard only: Tab reaches Sign in and Enter starts the sign-in | ✅ |  |
| C-SET-70 | signed in › C-SET-70 an unknown address shows "Page not found" inside the console shell; Back to dashboard returns | ✅ |  |
| C-SET-71 | signed in › C-SET-71 /no-access for a signed-in user offers Back to your dashboard | ✅ |  |
| C-SET-72 | signed in › C-SET-72 the wizard's pages for a signed-in admin do not show a form either | ✅ |  |

## console/tenant-settings

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-TNS-01 | saving the panels › C-TNS-01 rate limits: requests, window and per-IP saved; the API returns exactly what was entered | ✅ |  |
| C-TNS-02 | saving the panels › C-TNS-02 rate limits: the Enabled switch is sent as entered (the request is stubbed so rate limiting never turns on for the stack) | ✅ |  |
| C-TNS-03 | saving the panels › C-TNS-03 audit: retention, log level and PII masking saved; the API returns exactly what was entered | ✅ |  |
| C-TNS-04 | saving the panels › C-TNS-04 maintenance: message and schedule saved (maintenance stays off); the datetimes round-trip through a reload | ✅ |  |
| C-TNS-05 | saving the panels › C-TNS-05 maintenance: clearing the schedule saves null for both | ✅ |  |
| C-TNS-06 | saving the panels › C-TNS-06 maintenance: the Enabled switch is sent as entered (stubbed, so the tenant is never put into maintenance) | ✅ |  |
| C-TNS-10 | required fields, formats and boundaries › C-TNS-10 maintenance: an empty message is refused with "Message is required"; no request | ✅ |  |
| C-TNS-11 | required fields, formats and boundaries › C-TNS-11 maintenance: a scheduled end that is not after the start is refused; no request | ✅ |  |
| C-TNS-12 | required fields, formats and boundaries › C-TNS-12 numbers below 1 are refused with "Must be at least 1" on all three number fields; no request | ✅ |  |
| C-TNS-13 | required fields, formats and boundaries › C-TNS-13 boundaries the client and the server share: 1 and the maximum are saved, for every number | ✅ |  |
| C-TNS-14 | required fields, formats and boundaries › C-TNS-14 a maintenance message over 500 characters is refused on the field; no request | ✅ |  |
| C-TNS-15 | required fields, formats and boundaries › C-TNS-15 the server enforces its own bounds (crafted requests): 0 and one past the maximum, unknown keys, wrong types, empty bodies | ✅ |  |
| C-TNS-16 | required fields, formats and boundaries › C-TNS-16 a number above the server's maximum is refused on the field before a request is sent | ❌ | [UIX-253](../../../planning/backlog/14-frontend/UIX-253-settings-forms-lack-the-server-bounds-and-the-whitespace-rule.md) |
| C-TNS-17 | required fields, formats and boundaries › C-TNS-17 a whitespace-only maintenance message is refused on the field before a request is sent | ❌ | [UIX-253](../../../planning/backlog/14-frontend/UIX-253-settings-forms-lack-the-server-bounds-and-the-whitespace-rule.md) |
| C-TNS-18 | required fields, formats and boundaries › C-TNS-18 clearing a number field leaves it empty so a new number can be typed | ❌ | [UIX-270](../../../planning/backlog/14-frontend/UIX-270-settings-number-inputs-reset-an-empty-field-to-1.md) |
| C-TNS-20 | double submit and server errors › C-TNS-20 rate-limit: a double click on Save Changes sends exactly one PUT | ✅ |  |
| C-TNS-21 | double submit and server errors › C-TNS-21 audit: a double click on Save Changes sends exactly one PUT | ✅ |  |
| C-TNS-22 | double submit and server errors › C-TNS-22 maintenance: a double click on Save Changes sends exactly one PUT | ✅ |  |
| C-TNS-23 | double submit and server errors › C-TNS-23 rate-limit: PUT answers 500 (stubbed): error toast, no success, the values stay, Save Changes is usable again | ✅ |  |
| C-TNS-24 | double submit and server errors › C-TNS-24 audit: PUT answers 500 (stubbed): error toast, no success, the values stay, Save Changes is usable again | ✅ |  |
| C-TNS-25 | double submit and server errors › C-TNS-25 maintenance: PUT answers 500 (stubbed): error toast, no success, the values stay, Save Changes is usable again | ✅ |  |
| C-TNS-26 | double submit and server errors › C-TNS-26 a real 4xx: the server refuses a value the form let through; the message is shown, the value stays, nothing is saved | ✅ |  |
| C-TNS-27 | double submit and server errors › C-TNS-27 rate-limit: when the config cannot be loaded the panel says so and offers no form (it never saves defaults) | ✅ |  |
| C-TNS-28 | double submit and server errors › C-TNS-28 audit: when the config cannot be loaded the panel says so and offers no form (it never saves defaults) | ✅ |  |
| C-TNS-29 | double submit and server errors › C-TNS-29 maintenance: when the config cannot be loaded the panel says so and offers no form (it never saves defaults) | ✅ |  |
| C-TNS-30 | reload, back and tabs › C-TNS-30 an unsaved edit asks before the page is reloaded | ❌ | [UIX-254](../../../planning/backlog/14-frontend/UIX-254-settings-panels-drop-unsaved-edits-without-a-prompt.md) |
| C-TNS-31 | reload, back and tabs › C-TNS-31 nothing is written by a reload or by switching tabs with an unsaved edit | ✅ |  |
| C-TNS-32 | reload, back and tabs › C-TNS-32 the open tab is in the URL: it survives a reload; the default tab leaves no ?tab=; an unknown tab falls back to the default | ✅ |  |
| C-TNS-33 | reload, back and tabs › C-TNS-33 one press of Back returns to the previous tab | ❌ | [UIX-256](../../../planning/backlog/14-frontend/UIX-256-settings-tab-change-adds-two-history-entries.md) |
| C-TNS-40 | keyboard and accessibility › C-TNS-40 keyboard only: Tab to the fields, type, toggle the switch with Space, Enter saves | ✅ |  |
| C-TNS-41 | keyboard and accessibility › C-TNS-41 keyboard only: the Log Level select opens with Enter, ArrowDown picks, focus stays on it; Save with the keyboard | ✅ |  |
| C-TNS-42 | keyboard and accessibility › C-TNS-42 the tabs are reachable by keyboard: ArrowRight moves between them and shows the panel | ✅ |  |
| C-TNS-43 | keyboard and accessibility › C-TNS-43 axe scan and raw-key check: every tab, with errors shown and in the load-failed state | ✅ |  |
| C-TNS-50 | general tab › C-TNS-50 General is the default tab: the tenant's console and login URLs and the members card, beside the three panel tabs | ✅ |  |
| C-TNS-51 | general tab › C-TNS-51 the members card lists the current tenant's members for an admin who holds tenant:read | ❌ | [UIX-257](../../../planning/backlog/14-frontend/UIX-257-settings-general-members-fail-for-an-admin-who-is-not-a-member.md) |
| C-TNS-52 | general tab › C-TNS-52 a real 4xx on Add Member: the server refuses a non-member admin; the message is shown, the dialog and the ticked user stay, nothing is added | ✅ |  |
| C-TNS-53 | general tab › C-TNS-53 invite a member from the settings page (the send is stubbed: the stack has no email provider): payload and toast | ✅ |  |
| C-TNS-54 | general tab › C-TNS-54 POST members answers 500 (stubbed) from the settings page: error toast, the dialog stays, nothing added | ✅ |  |
| C-TNS-55 | general tab › C-TNS-55 the General tab survives a reload (the default tab has no ?tab=) | ✅ |  |
| C-TNS-56 | general tab › C-TNS-56 axe scan and raw-key check: the General tab and the add and invite dialogs | ✅ |  |
| C-TNS-60 | permission denied for a lesser role › C-TNS-60 a tenant:read-only admin sees only the General tab; the panel URLs fall back to it | ✅ |  |
| C-TNS-61 | permission denied for a lesser role › C-TNS-61 a tenant-setting:read-only admin sees the three panels but no General tab | ✅ |  |
| C-TNS-62 | permission denied for a lesser role › C-TNS-62 a user with neither tenant-setting:read nor tenant:read is refused the page; the API answers 403 | ✅ |  |
| C-TNS-63 | permission denied for a lesser role › C-TNS-63 a read-only admin is not offered Save Changes (the panels are read-only for a role that cannot update) | ❌ | [UIX-269](../../../planning/backlog/14-frontend/UIX-269-tenant-and-settings-pages-offer-actions-the-role-cannot-perform.md) |
| C-TNS-64 | permission denied for a lesser role › C-TNS-64 writes from a read-only session are refused by the server (403, step-up held), nothing changes | ✅ |  |

## console/tenants

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-TEN-01 | create tenant › C-TEN-01 happy path: name, display name and description saved as entered; the new tenant is listed | ✅ |  |
| C-TEN-02 | create tenant › C-TEN-02 the Status chosen on the create form is the status the tenant gets | ❌ | [UIX-263](../../../planning/backlog/14-frontend/UIX-263-tenant-create-status-select-is-ignored.md) |
| C-TEN-03 | create tenant › C-TEN-03 required fields empty: one error per field, summary, aria-invalid, no request | ✅ |  |
| C-TEN-04 | create tenant › C-TEN-04 the name field only lets slug characters in, lowercased; the pattern and reserved rules refuse the rest | ✅ |  |
| C-TEN-05 | create tenant › C-TEN-05 boundaries: name 2/3/63/64, unicode and whitespace-only; display name 255/256; description 7/8/200/201 | ✅ |  |
| C-TEN-06 | create tenant › C-TEN-06 boundaries saved by the server: 3 and 63 character names, 255 character display name, 8 and 200 character descriptions | ✅ |  |
| C-TEN-07 | create tenant › C-TEN-07 the server enforces the same limits as the form (crafted requests) | ✅ |  |
| C-TEN-08 | create tenant › C-TEN-08 a display name past the 255 column is refused by the server, not stored cut or answered 500 | ❌ | [TEN-029](../../../planning/backlog/04-tenancy-clients-setup/TEN-029-tenant-display-name-over-255-answers-500.md) |
| C-TEN-09 | create tenant › C-TEN-09 duplicate name: refused on the field, one POST answers 409, nothing created | ✅ |  |
| C-TEN-10 | create tenant › C-TEN-10 a reserved name typed past the form is refused by the server on the Name field | ✅ |  |
| C-TEN-11 | create tenant › C-TEN-11 a name released by a deleted tenant stays reserved for it: refused on the Name field | ✅ |  |
| C-TEN-12 | create tenant › C-TEN-12 double click on Create Tenant: exactly one POST, one tenant | ✅ |  |
| C-TEN-13 | create tenant › C-TEN-13 POST answers 500 (stubbed): error toast, the form keeps its values and is usable again | ✅ |  |
| C-TEN-14 | create tenant › C-TEN-14 reload with a half-filled form prompts first; the reloaded form is empty and nothing was created | ✅ |  |
| C-TEN-15 | create tenant › C-TEN-15 Cancel with edits asks first: Keep editing keeps them, Discard changes leaves; a clean form leaves without asking | ✅ |  |
| C-TEN-16 | create tenant › C-TEN-16 after a successful create, browser Back sends no POST and leaves one tenant | ✅ |  |
| C-TEN-17 | create tenant › C-TEN-17 keyboard only: Tab through name, display name, description and status; Enter creates the tenant | ✅ |  |
| C-TEN-18 | create tenant › C-TEN-18 axe scan and raw-key check: the empty form, every error shown, the discard dialog | ✅ |  |
| C-TEN-19 | create tenant › C-TEN-19 a 200 character description of multi-byte characters is saved | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-TEN-20 | edit tenant › C-TEN-20 happy path: display name and description saved; the name and status are unchanged | ✅ |  |
| C-TEN-21 | edit tenant › C-TEN-21 renaming moves the tenant: the toast names the new console URL and the API holds the new name | ✅ |  |
| C-TEN-22 | edit tenant › C-TEN-22 edit with the required fields cleared: errors, summary, no PUT | ✅ |  |
| C-TEN-23 | edit tenant › C-TEN-23 edit: name of 2 and 64 characters, a reserved name, a 256 character display name, a 201 character description | ✅ |  |
| C-TEN-24 | edit tenant › C-TEN-24 renaming to another tenant's name: one PUT answers 409, the error is on the Name field, nothing renamed | ✅ |  |
| C-TEN-25 | edit tenant › C-TEN-25 double click on Update Tenant: exactly one PUT | ✅ |  |
| C-TEN-26 | edit tenant › C-TEN-26 PUT answers 500 (stubbed): error toast, the edit stays in the form, nothing saved | ✅ |  |
| C-TEN-27 | edit tenant › C-TEN-27 an unknown id and a malformed id show "Tenant not found", with no raw keys | ✅ |  |
| C-TEN-28 | edit tenant › C-TEN-28 the system tenant: name disabled, Update Tenant disabled, a warning says why; the API refuses to rename it | ✅ |  |
| C-TEN-29 | edit tenant › C-TEN-29 back with an unsaved edit asks first; Keep editing keeps it; a saved form leaves without asking; reload shows the saved value | ✅ |  |
| C-TEN-30 | edit tenant › C-TEN-30 reload with an unsaved edit prompts first; nothing is written | ✅ |  |
| C-TEN-31 | edit tenant › C-TEN-31 keyboard only: Tab to the display name, replace it, Enter saves | ✅ |  |
| C-TEN-32 | edit tenant › C-TEN-32 axe scan and raw-key check: the edit form, with errors, the discard dialog and the not-found state | ✅ |  |
| C-TEN-40 | tenant status and delete › C-TEN-40 the row menu offers only the transitions valid for the status (pending, active, inactive, suspended) | ✅ |  |
| C-TEN-41 | tenant status and delete › C-TEN-41 Deactivate from the row: the dialog explains the effect; toast, the row says Inactive, the API agrees | ✅ |  |
| C-TEN-42 | tenant status and delete › C-TEN-42 Suspend from the details header (sign-in of a suspended tenant is covered by suspended-tenant.spec.ts); after a reload the badge says Suspended and Activate is offered | ✅ |  |
| C-TEN-43 | tenant status and delete › C-TEN-43 Activate a pending tenant from the row | ✅ |  |
| C-TEN-44 | tenant status and delete › C-TEN-44 double click on the status confirm: exactly one PUT | ✅ |  |
| C-TEN-45 | tenant status and delete › C-TEN-45 Cancel and Escape on the status confirm send nothing and leave the status | ✅ |  |
| C-TEN-46 | tenant status and delete › C-TEN-46 PUT /status answers 500 (stubbed): error toast, no success claimed, the status stays | ✅ |  |
| C-TEN-47 | tenant status and delete › C-TEN-47 delete from the row: the button waits for the exact name; toast, gone from the list and the API | ✅ |  |
| C-TEN-48 | tenant status and delete › C-TEN-48 delete from the details header lands on /tenants | ✅ |  |
| C-TEN-49 | tenant status and delete › C-TEN-49 double click on Delete: exactly one DELETE | ✅ |  |
| C-TEN-50 | tenant status and delete › C-TEN-50 Cancel with the name typed sends no DELETE; the tenant stays | ✅ |  |
| C-TEN-51 | tenant status and delete › C-TEN-51 DELETE answers 500 (stubbed): error toast, the tenant stays listed | ✅ |  |
| C-TEN-52 | tenant status and delete › C-TEN-52 the server checks confirm_name: a wrong or missing name is refused (crafted requests), the tenant stays | ✅ |  |
| C-TEN-53 | tenant status and delete › C-TEN-53 the status endpoint refuses a value outside the four statuses (crafted request) | ✅ |  |
| C-TEN-54 | tenant status and delete › C-TEN-54 the root (system) tenant has no status actions and no Delete, in the row or the header; the API refuses both | ✅ |  |
| C-TEN-55 | tenant status and delete › C-TEN-55 keyboard only: row menu, Suspend Tenant, confirm with the keyboard | ✅ |  |
| C-TEN-56 | tenant status and delete › C-TEN-56 keyboard only: type the name, Tab to Delete, Enter | ✅ |  |
| C-TEN-57 | tenant status and delete › C-TEN-57 axe scan and raw-key check: the row menu, the status dialog, the delete dialog and the toast | ✅ |  |
| C-TEN-58 | tenant status and delete › C-TEN-58 after a status change the details header shows the new status and offers the transitions of the new status | ❌ | [UIX-265](../../../planning/backlog/14-frontend/UIX-265-tenant-details-header-keeps-old-status.md) |
| C-TEN-60 | tenant members › C-TEN-60 add a member: search, tick, Add Member; toast, listed with the Member badge, the API has the row | ✅ |  |
| C-TEN-61 | tenant members › C-TEN-61 adding the first member as Owner (root IT) makes a pending tenant active | ✅ |  |
| C-TEN-62 | tenant members › C-TEN-62 a user who is already a member is not offered again in Add Member | ❌ | [UIX-268](../../../planning/backlog/14-frontend/UIX-268-add-member-keeps-offering-existing-members.md) |
| C-TEN-63 | tenant members › C-TEN-63 Add Member sends exactly one POST and adds one member | ✅ |  |
| C-TEN-64 | tenant members › C-TEN-64 POST members answers 500 (stubbed): error toast, the dialog stays with the user ticked, nothing added | ✅ |  |
| C-TEN-65 | tenant members › C-TEN-65 Cancel and Escape on Add Member write nothing; reopening shows no leftover selection | ✅ |  |
| C-TEN-66 | tenant members › C-TEN-66 change a member's role: Save role waits for a change; toast "Role updated", the badge and the API agree | ✅ |  |
| C-TEN-67 | tenant members › C-TEN-67 PATCH role answers 500 (stubbed): error toast, no success, the role stays | ✅ |  |
| C-TEN-68 | tenant members › C-TEN-68 the role endpoint refuses a role outside owner/admin/member, and a second owner (crafted requests) | ✅ |  |
| C-TEN-69 | tenant members › C-TEN-69 invite a member (the send is stubbed, the stack has no email provider): Send invitation waits for a valid email; toast names the address; one POST | ✅ |  |
| C-TEN-70 | tenant members › C-TEN-70 invite server rules: an email over 255 characters, a malformed email and an unknown role are refused (crafted requests) | ✅ |  |
| C-TEN-71 | tenant members › C-TEN-71 POST invites answers 500 (stubbed): error toast, the dialog keeps the address, no success | ✅ |  |
| C-TEN-72 | tenant members › C-TEN-72 transfer ownership (root IT reassigning): Transfer needs a new owner and a reason; roles swap, the API agrees | ✅ |  |
| C-TEN-73 | tenant members › C-TEN-73 PATCH role answers 500 on a transfer (stubbed): error toast, the owner stays | ✅ |  |
| C-TEN-74 | tenant members › C-TEN-74 with no other active member the transfer dialog says so and offers nothing to pick | ✅ |  |
| C-TEN-75 | tenant members › C-TEN-75 remove a member: type their username; toast, gone from the list and the API; the owner has no Remove | ✅ |  |
| C-TEN-76 | tenant members › C-TEN-76 Cancel on Remove sends no DELETE; DELETE answering 500 (stubbed) shows an error and keeps the member | ✅ |  |
| C-TEN-77 | tenant members › C-TEN-77 a removed member's account in the tenant is deactivated: they are no longer listed as an active member | ✅ |  |
| C-TEN-78 | tenant members › C-TEN-78 the members search filters by name, email and username; a miss shows "No members found"; the tab survives a reload | ✅ |  |
| C-TEN-79 | tenant members › C-TEN-79 a tenant's members cannot be reached through another tenant's URL (crafted requests answer 404) | ✅ |  |
| C-TEN-80 | tenant members › C-TEN-80 keyboard only: Enter opens Add Member, Space ticks the user, Enter on Add Member | ✅ |  |
| C-TEN-81 | tenant members › C-TEN-81 axe scan and raw-key check: the members tab and the add, invite, role, transfer and remove dialogs | ✅ |  |
| C-TEN-82 | tenant members › C-TEN-82 closing a dialog by Escape returns focus to the control that opened it | ✅ |  |
| C-TEN-83 | tenant members › C-TEN-83 the Add Member search narrows the list of users to what was typed | ❌ | [UIX-266](../../../planning/backlog/14-frontend/UIX-266-add-member-search-is-never-sent.md) |
| C-TEN-84 | tenant members › C-TEN-84 inviting a member while no email delivery is configured is answered with a message the admin can act on, not a bare 500 | ❌ | [TEN-030](../../../planning/backlog/04-tenancy-clients-setup/TEN-030-tenant-member-invite-answers-500-without-email-delivery.md) |
| C-TEN-85 | tenant members › C-TEN-85 double click on Add Member in the dialog: exactly one POST | ❌ | [UIX-267](../../../planning/backlog/14-frontend/UIX-267-tenant-member-dialogs-accept-a-second-click.md) |
| C-TEN-86 | tenant members › C-TEN-86 double click on Save role: exactly one PATCH | ❌ | [UIX-267](../../../planning/backlog/14-frontend/UIX-267-tenant-member-dialogs-accept-a-second-click.md) |
| C-TEN-87 | tenant members › C-TEN-87 double click on Send invitation: exactly one POST | ❌ | [UIX-267](../../../planning/backlog/14-frontend/UIX-267-tenant-member-dialogs-accept-a-second-click.md) |
| C-TEN-88 | tenant members › C-TEN-88 double click on Transfer Ownership: exactly one PATCH | ❌ | [UIX-267](../../../planning/backlog/14-frontend/UIX-267-tenant-member-dialogs-accept-a-second-click.md) |
| C-TEN-89 | tenant members › C-TEN-89 adding a user who is already a member is refused by the API with 409; nothing is duplicated | ✅ |  |
| C-TEN-90 | create tenant › C-TEN-90 a display name or a description of nothing but spaces is refused on the field; no request | ❌ | [UIX-261](../../../planning/backlog/14-frontend/UIX-261-tenant-form-accepts-whitespace-only-text.md) |
| C-TEN-100 | tenants listing and details › C-TEN-100 search finds a tenant by name; a miss shows the empty state with no raw keys | ✅ |  |
| C-TEN-101 | tenants listing and details › C-TEN-101 search finds a tenant by display name alone | ❌ | [UIX-262](../../../planning/backlog/14-frontend/UIX-262-tenants-search-requires-the-term-in-name-and-display-name.md) |
| C-TEN-102 | tenants listing and details › C-TEN-102 the status filter offers every status a tenant can have, narrows the list and survives a reload | ✅ |  |
| C-TEN-103 | tenants listing and details › C-TEN-103 the status filter can select Pending, the status every new tenant starts in | ❌ | [UIX-264](../../../planning/backlog/14-frontend/UIX-264-tenants-status-filter-has-no-pending.md) |
| C-TEN-104 | tenants listing and details › C-TEN-104 a row opens the details page; browser Back returns to the same filtered list | ✅ |  |
| C-TEN-105 | tenants listing and details › C-TEN-105 the details page shows the tenant, its console and login URLs and the Members tab | ✅ |  |
| C-TEN-106 | tenants listing and details › C-TEN-106 axe scan and raw-key check: the listing, the details page and the Members tab | ✅ |  |
| C-TEN-107 | tenants listing and details › C-TEN-107 keyboard only: Tab reaches search, then New Tenant; Enter opens /tenants/create | ✅ |  |
| C-TEN-108 | tenants listing and details › C-TEN-108 reload on the Members tab keeps the tab | ✅ |  |
| C-TEN-120 | permission denied for a lesser role › C-TEN-120 a tenant:read-only admin sees the list but not New Tenant; /tenants/create and /tenants/:id/edit are refused | ✅ |  |
| C-TEN-121 | permission denied for a lesser role › C-TEN-121 a tenant:read-only admin is not offered Edit, status, Delete, Add Member, Invite or a member menu | ❌ | [UIX-269](../../../planning/backlog/14-frontend/UIX-269-tenant-and-settings-pages-offer-actions-the-role-cannot-perform.md) |
| C-TEN-122 | permission denied for a lesser role › C-TEN-122 writes from a tenant:read-only session are refused by the server (403), nothing changes | ✅ |  |
| C-TEN-123 | permission denied for a lesser role › C-TEN-123 a user with no tenant permission cannot read tenants: the route is refused and the API answers 403 | ✅ |  |
| C-TEN-124 | permission denied for a lesser role › C-TEN-124 a lesser admin cannot make themselves a tenant owner or grant themselves a role | ✅ |  |
| C-TEN-140 | cross-tenant isolation › C-TEN-140 another tenant's members and an unknown tenant answer 404 on every member route (crafted requests) | ✅ |  |
| C-TEN-141 | cross-tenant isolation › C-TEN-141 a tenant's users are not in the root tenant's user list or search | ✅ |  |
| C-TEN-142 | cross-tenant isolation › C-TEN-142 tenant names are global: a second tenant cannot take another tenant's name, in any case | ✅ |  |

The Playwright HTML report for this run is [`html/index.html`](html/index.html) (open it with `npx playwright show-report <dir>/html`).
