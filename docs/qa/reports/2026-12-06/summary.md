# QA report

Generated 2026-12-07T01:07:33.108Z by `npm run qa:report` (web/e2e). Run status: **passed**.

Outcomes: ✅ pass, ❌ known bug (fails on a filed ticket, `knownBug()`), 💥 unexpected failure, ⚠️ flaky (passed on retry), ❓ a known-bug case that now passes (update the ticket), ⏭️ skipped.

| Area | Cases | ✅ Pass | ❌ Known bug | 💥 Fail | ⚠️ Flaky | ❓ Fixed? | ⏭️ Skipped |
|---|---|---|---|---|---|---|---|
| console/other | 5 | 5 | 0 | 0 | 0 | 0 | 0 |
| console/users | 72 | 58 | 14 | 0 | 0 | 0 | 0 |
| identity/other | 15 | 15 | 0 | 0 | 0 | 0 | 0 |
| **Total** | 92 | 78 | 14 | 0 | 0 | 0 | 0 |

## Tickets filed from these cases

- [IDP-036](../../../planning/backlog/06-idp-users-privacy/IDP-036-deleted-users-listing-is-always-empty.md) — GET /users?deleted=true returns no rows, so a deleted account cannot be found for erasure
- [IDP-037](../../../planning/backlog/06-idp-users-privacy/IDP-037-admin-can-delete-their-own-account.md) — the management API lets an admin delete their own account, ending their session and possibly the last super-admin
- [UIX-212](../../../planning/backlog/14-frontend/UIX-212-console-phone-field-stores-display-format-not-e164.md) — the console stores the display format "+1 (202) 555-0143" instead of E.164
- [UIX-213](../../../planning/backlog/14-frontend/UIX-213-metadata-key-input-drops-capital-letters.md) — the key input strips capitals before lower-casing ("Department" becomes "epartment")
- [UIX-214](../../../planning/backlog/14-frontend/UIX-214-phone-country-picker-has-no-accessible-name.md) — the phone field's country picker is a button with no accessible name (axe button-name, critical)
- [UIX-215](../../../planning/backlog/14-frontend/UIX-215-top-bar-search-shortcut-hint-fails-contrast.md) — the ⌘K hint in the top bar fails WCAG 1.4.3 contrast on every console page
- [UIX-216](../../../planning/backlog/14-frontend/UIX-216-user-details-activate-copy-ignores-current-status.md) — the details page always shows the "inactive" activation copy, also for suspended and pending users
- [UIX-217](../../../planning/backlog/14-frontend/UIX-217-user-menus-offer-actions-the-role-cannot-perform.md) — the user row and details menus offer write actions the caller's role cannot perform
- [UIX-218](../../../planning/backlog/14-frontend/UIX-218-status-badges-print-the-api-enum.md) — status badges and the status filter print the API enum ("suspended") instead of catalog copy
- [UIX-219](../../../planning/backlog/14-frontend/UIX-219-confirm-buttons-accept-a-second-click-in-flight.md) — Assign Roles accepts a second click while the first POST is in flight
- [UIX-220](../../../planning/backlog/14-frontend/UIX-220-user-role-rows-nest-a-button-inside-a-button.md) — each role row is a role=button that contains the "Open menu" button (axe nested-interactive)
- [UIX-221](../../../planning/backlog/14-frontend/UIX-221-keyboard-select-drops-focus-to-body.md) — picking an option in the Status select with the keyboard drops focus to <body>
- [UIX-222](../../../planning/backlog/14-frontend/UIX-222-optional-phone-cannot-be-removed.md) — an emptied phone field still holds the dial code ("+1"), fails validation, and the phone cannot be removed

## console/other

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| — | an edited state on the callback: error page, no token request, no session | ✅ |  |
| — | sign in, log out, then reload: the user stays signed out | ✅ |  |
| — | a suspended tenant cannot be signed in to from the console | ✅ |  |
| — | the hosted login of a suspended tenant refuses to show the form | ✅ |  |
| — | a step-up-protected save prompts for a second factor, then saves | ✅ |  |

## console/users

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-USR-01 | create user › C-USR-01 happy path: every field, saved as entered | ✅ |  |
| C-USR-02 | create user › C-USR-02 required fields empty: inline errors, summary, no request | ✅ |  |
| C-USR-03 | create user › C-USR-03 invalid formats: username, email, phone, weak password | ✅ |  |
| C-USR-04 | create user › C-USR-04 boundaries: username 2/3/50/51, unicode, whitespace-only; email 255 | ✅ |  |
| C-USR-05 | create user › C-USR-05 boundaries saved by the server: 3 and 50 character usernames | ✅ |  |
| C-USR-06 | create user › C-USR-06 password boundaries follow the tenant policy (min-1, min, max, max+1) | ✅ |  |
| C-USR-07 | create user › C-USR-07 duplicate username: refused on the field, nothing created | ✅ |  |
| C-USR-08 | create user › C-USR-08 duplicate email: refused on the field | ✅ |  |
| C-USR-09 | create user › C-USR-09 duplicate username in another case is refused (usernames are case-insensitive) | ✅ |  |
| C-USR-10 | create user › C-USR-10 double submit: one POST, one user | ✅ |  |
| C-USR-11 | create user › C-USR-11 server error: the message is shown, the form keeps its values | ✅ |  |
| C-USR-12 | create user › C-USR-12 a password the server refuses (breached list) is reported on the field | ✅ |  |
| C-USR-13 | create user › C-USR-13 refresh mid-form: the browser asks first, nothing is created | ✅ |  |
| C-USR-14 | create user › C-USR-14 back mid-form: "Discard changes?" keeps or drops the edit; back after create does not resubmit | ✅ |  |
| C-USR-15 | create user › C-USR-15 keyboard only: fill and submit the form without a pointer | ✅ |  |
| C-USR-16 | create user › C-USR-16 axe scan and raw-key check: empty form, then with every error shown | ❌ | [UIX-214](../../../planning/backlog/14-frontend/UIX-214-phone-country-picker-has-no-accessible-name.md) |
| C-USR-17 | create user › C-USR-17 the phone is stored in E.164, whatever the form displays | ❌ | [UIX-212](../../../planning/backlog/14-frontend/UIX-212-console-phone-field-stores-display-format-not-e164.md) |
| C-USR-18 | create user › C-USR-18 a metadata key typed with capitals keeps every letter | ❌ | [UIX-213](../../../planning/backlog/14-frontend/UIX-213-metadata-key-input-drops-capital-letters.md) |
| C-USR-19 | create user › C-USR-19 keyboard only: choosing a status keeps focus on the field, so Tab goes on to Password | ❌ | [UIX-221](../../../planning/backlog/14-frontend/UIX-221-keyboard-select-drops-focus-to-body.md) |
| C-USR-20 | edit user › C-USR-20 happy path: from the details page, saved, back on the details page | ✅ |  |
| C-USR-21 | edit user › C-USR-21 edit has no password field; required fields emptied: errors, no request | ✅ |  |
| C-USR-22 | edit user › C-USR-22 invalid formats and boundaries: 51-character username, bad email | ✅ |  |
| C-USR-23 | edit user › C-USR-23 renaming onto another user's username or email is refused on the field | ✅ |  |
| C-USR-24 | edit user › C-USR-24 double submit: one PUT | ✅ |  |
| C-USR-25 | edit user › C-USR-25 server error: shown, the edit is kept | ✅ |  |
| C-USR-26 | edit user › C-USR-26 an unknown or malformed id shows "User not found", not a crash | ✅ |  |
| C-USR-27 | edit user › C-USR-27 back with unsaved edits asks first; refresh after saving shows the saved values | ✅ |  |
| C-USR-28 | edit user › C-USR-28 keyboard only: change a field and save with Enter | ✅ |  |
| C-USR-29 | edit user › C-USR-29 axe scan and raw-key check: edit form and the discard dialog | ✅ |  |
| C-USR-30 | user status › C-USR-30 deactivate from the list row: confirm, toast, badge, saved | ✅ |  |
| C-USR-31 | user status › C-USR-31 the row menu offers only the transitions valid for each status | ✅ |  |
| C-USR-32 | user status › C-USR-32 suspend from the details page signs the user out of the hosted login; activate restores it | ✅ |  |
| C-USR-33 | user status › C-USR-33 activating a suspended user explains that case, not the inactive one | ❌ | [UIX-216](../../../planning/backlog/14-frontend/UIX-216-user-details-activate-copy-ignores-current-status.md) |
| C-USR-34 | user status › C-USR-34 double click on confirm: one PATCH | ✅ |  |
| C-USR-35 | user status › C-USR-35 Cancel and Escape send nothing and leave the status | ✅ |  |
| C-USR-36 | user status › C-USR-36 server error: the message is shown, the status is unchanged on screen | ✅ |  |
| C-USR-37 | user status › C-USR-37 keyboard only: open the row menu, pick Suspend, confirm | ✅ |  |
| C-USR-38 | user status › C-USR-38 axe scan and raw-key check: status confirm dialog and the toast | ✅ |  |
| C-USR-40 | delete user › C-USR-40 from the details page: type-to-confirm, toast, back on the list, soft-deleted | ✅ |  |
| C-USR-41 | delete user › C-USR-41 from the list row; the deleted user is then listed under Show › deleted with erasure only | ❌ | [IDP-036](../../../planning/backlog/06-idp-users-privacy/IDP-036-deleted-users-listing-is-always-empty.md) |
| C-USR-42 | delete user › C-USR-42 double click on Delete: one DELETE | ❌ | [UIX-219](../../../planning/backlog/14-frontend/UIX-219-confirm-buttons-accept-a-second-click-in-flight.md) |
| C-USR-43 | delete user › C-USR-43 Cancel sends nothing; the user is still there | ✅ |  |
| C-USR-44 | delete user › C-USR-44 server error: the message is shown and the user stays | ✅ |  |
| C-USR-45 | delete user › C-USR-45 a deleted user can no longer sign in | ✅ |  |
| C-USR-46 | delete user › C-USR-46 an admin cannot delete their own account from the console | ❌ | [IDP-037](../../../planning/backlog/06-idp-users-privacy/IDP-037-admin-can-delete-their-own-account.md) |
| C-USR-47 | delete user › C-USR-47 keyboard only: type the name and confirm with Enter on the button | ✅ |  |
| C-USR-48 | delete user › C-USR-48 axe scan and raw-key check: delete dialog | ✅ |  |
| C-USR-50 | user roles › C-USR-50 assign one role: toast, listed on the tab, saved | ✅ |  |
| C-USR-51 | user roles › C-USR-51 nothing selected: Assign is disabled; already-assigned roles are not offered | ✅ |  |
| C-USR-52 | user roles › C-USR-52 double click on Assign: one POST | ❌ | [UIX-219](../../../planning/backlog/14-frontend/UIX-219-confirm-buttons-accept-a-second-click-in-flight.md) |
| C-USR-53 | user roles › C-USR-53 remove a role: confirm, toast, gone, the role itself kept | ✅ |  |
| C-USR-54 | user roles › C-USR-54 more roles than one request allows (Select All over 10): the server's refusal is shown | ✅ |  |
| C-USR-55 | user roles › C-USR-55 server error on assign: shown, the dialog keeps the selection | ✅ |  |
| C-USR-56 | user roles › C-USR-56 a role of another tenant cannot be assigned through the API | ✅ |  |
| C-USR-57 | user roles › C-USR-57 keyboard only: open the dialog, search, tick, assign | ✅ |  |
| C-USR-58 | user roles › C-USR-58 axe scan and raw-key check: roles tab and assign dialog | ❌ | [UIX-220](../../../planning/backlog/14-frontend/UIX-220-user-role-rows-nest-a-button-inside-a-button.md) |
| C-USR-59 | user roles › C-USR-59 closing the dialog sends nothing | ✅ |  |
| C-USR-60 | users listing › C-USR-60 search by username, email and phone finds the user; a miss shows the empty state | ✅ |  |
| C-USR-61 | users listing › C-USR-61 the status filter narrows the list and survives a reload | ✅ |  |
| C-USR-62 | users listing › C-USR-62 a row opens the details page; back returns to the same filtered list | ✅ |  |
| C-USR-63 | users listing › C-USR-63 status is shown as a translated label, not the raw enum | ❌ | [UIX-218](../../../planning/backlog/14-frontend/UIX-218-status-badges-print-the-api-enum.md) |
| C-USR-64 | users listing › C-USR-64 axe scan and raw-key check: listing, details tabs, row menu | ✅ |  |
| C-USR-65 | users listing › C-USR-65 keyboard only: Tab reaches search, New User and a row menu; Enter on New User opens the form | ✅ |  |
| C-USR-70 | permission denied for a lesser role › C-USR-70 a user:read-only admin sees the list but no write controls, and /users/create is refused | ✅ |  |
| C-USR-71 | permission denied for a lesser role › C-USR-71 a user:read-only admin is not offered Edit, status or Delete actions | ❌ | [UIX-217](../../../planning/backlog/14-frontend/UIX-217-user-menus-offer-actions-the-role-cannot-perform.md) |
| C-USR-72 | permission denied for a lesser role › C-USR-72 writes from a user:read-only session are refused by the server (403), nothing changes | ✅ |  |
| C-USR-73 | permission denied for a lesser role › C-USR-73 a lesser admin cannot grant themselves super-admin | ✅ |  |
| C-USR-75 | users listing › C-USR-75 the top bar's ⌘K hint meets colour contrast | ❌ | [UIX-215](../../../planning/backlog/14-frontend/UIX-215-top-bar-search-shortcut-hint-fails-contrast.md) |
| C-USR-76 | cross-tenant isolation › C-USR-76 another tenant's user is not found in this console: details, edit, search | ✅ |  |
| C-USR-77 | cross-tenant isolation › C-USR-77 the tenant API answers 404 for another tenant's user, for reads and writes alike | ✅ |  |
| C-USR-78 | cross-tenant isolation › C-USR-78 creating a user with another tenant's username succeeds: uniqueness is per tenant | ✅ |  |
| C-USR-80 | edit user › C-USR-80 clearing the phone on edit removes it | ❌ | [UIX-222](../../../planning/backlog/14-frontend/UIX-222-optional-phone-cannot-be-removed.md) |

## identity/other

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| — | a sign-in with an account return_to lands back on that page, nothing else does | ✅ |  |
| — | sign-in › password | ✅ |  |
| — | sign-in › a wrong TOTP code is refused and nothing reaches the relying party | ✅ |  |
| — | sign-in › password + TOTP, the code computed from the enrolled secret | ✅ |  |
| — | sign-in › forced password change before the first sign-in completes | ✅ |  |
| — | re-authentication › prompt=login shows the form over a live session | ✅ |  |
| — | re-authentication › max_age=0 forces a fresh sign-in | ✅ |  |
| — | re-authentication › acr_values=2 asks an acr=1 session for its second factor | ✅ |  |
| — | consent › a client that requires consent asks first: Deny refuses, Allow signs in | ✅ |  |
| — | logout › with post_logout_redirect_uri: back to the relying party, session ended | ✅ |  |
| — | logout › without post_logout_redirect_uri: confirm, then signed out on the hosted login | ✅ |  |
| — | recovery: a backup code stands in for the lost authenticator | ✅ |  |
| — | SMS sign-in › a wrong code is refused, the right one signs in to the relying party | ✅ |  |
| — | social sign-in with MFA: broker, second factor, back to the relying party | ✅ |  |
| — | social sign-in: a tampered state on the return leg never reaches the token endpoint | ✅ |  |

The Playwright HTML report for this run is [`html/index.html`](html/index.html) (open it with `npx playwright show-report <dir>/html`).
