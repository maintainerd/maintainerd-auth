# QA report

Generated 2026-12-19T02:26:13.908Z by `npm run qa:report` (web/e2e). Run status: **passed**.

Outcomes: ✅ pass, ❌ known bug (fails on a filed ticket, `knownBug()`), 💥 unexpected failure, ⚠️ flaky (passed on retry), ❓ a known-bug case that now passes (update the ticket), ⏭️ skipped.

| Area | Cases | ✅ Pass | ❌ Known bug | 💥 Fail | ⚠️ Flaky | ❓ Fixed? | ⏭️ Skipped |
|---|---|---|---|---|---|---|---|
| console/clients | 138 | 119 | 19 | 0 | 0 | 0 | 0 |
| console/roles | 98 | 87 | 11 | 0 | 0 | 0 | 0 |
| **Total** | 236 | 206 | 30 | 0 | 0 | 0 | 0 |

## Tickets filed from these cases

- [IAM-035](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-035-inactive-role-can-still-be-assigned-to-users.md) — POST /users/{id}/roles accepts an inactive role, although "Deactivate Role" says it can no longer be assigned
- [TEN-027](../../../planning/backlog/04-tenancy-clients-setup/TEN-027-client-name-rules-are-not-enforced-by-the-server.md) — the API accepts client names with capitals and treats "QA-X" and "qa-x" as two clients; only the console enforces ^[a-z0-9_-]+$
- [TEN-028](../../../planning/backlog/04-tenancy-clients-setup/TEN-028-client-display-name-accepts-only-spaces.md) — a display name of eight spaces passes both the form and the server: the client is saved with a blank name
- [UIX-223](../../../planning/backlog/14-frontend/UIX-223-slug-inputs-drop-capital-letters.md) — FormSlugField strips capital letters before lower-casing, so typing "read:Users" gives "read:sers"
- [UIX-224](../../../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) — a duplicate role name is answered 409 but shown only as a toast: the Name field carries no error
- [UIX-225](../../../planning/backlog/14-frontend/UIX-225-assign-dialogs-list-only-the-first-100-rows.md) — the assign-users dialog loads the first 100 users and filters them in the browser, so user 101 and later can never be found
- [UIX-226](../../../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) — the Add Permissions, Assign Users and Attach policy dialogs accept a second click while the first request is in flight
- [UIX-227](../../../planning/backlog/14-frontend/UIX-227-api-picker-combobox-has-no-accessible-name.md) — the "Select API" combobox button has no accessible name (axe button-name, critical)
- [UIX-228](../../../planning/backlog/14-frontend/UIX-228-client-form-offers-mtls-auth-methods-the-server-refuses.md) — TLS Client Auth and Self-Signed TLS Client Auth are offered, but the server refuses them (400) on save
- [UIX-229](../../../planning/backlog/14-frontend/UIX-229-uri-row-remove-button-has-no-accessible-name.md) — the trash button beside each redirect URI, logout URL and origin has no accessible name (axe button-name, critical)
- [UIX-230](../../../planning/backlog/14-frontend/UIX-230-client-connection-editor-controls-have-no-accessible-name.md) — the Default, Enabled and Allow token exchange switches and the Display order input of Edit Connection have no accessible name
- [UIX-231](../../../planning/backlog/14-frontend/UIX-231-add-api-dialog-search-matches-the-uuid-not-the-name.md) — the Add API search matches the API's UUID (the cmdk item value), so typing its name or display name finds nothing
- [UIX-232](../../../planning/backlog/14-frontend/UIX-232-client-search-requires-the-term-in-name-and-display-name.md) — the listing sends the search term as the name AND the display name, so a client is found only when both contain it
- [UIX-233](../../../planning/backlog/14-frontend/UIX-233-role-and-client-menus-offer-actions-the-role-cannot-perform.md) — the role row menu, the details header and the Permissions and Users tabs offer write actions the caller's role cannot perform
- [UIX-234](../../../planning/backlog/14-frontend/UIX-234-role-users-and-client-roles-rows-nest-a-button-inside-a-button.md) — each user row on the Users tab is a role=button that contains the "Open menu" button (axe nested-interactive)
- [UIX-235](../../../planning/backlog/14-frontend/UIX-235-client-type-select-loses-focus-after-a-keyboard-choice.md) — picking an option in a select with the keyboard drops focus to <body> (the client type select is also re-created when its value changes)

## console/clients

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-CLI-01 | create client › C-CLI-01 happy path, traditional web app: saved as entered; the secret is shown once and never again | ✅ |  |
| C-CLI-02 | create client › C-CLI-02 happy path, single page app: no secret, public client, URIs and web origins saved | ✅ |  |
| C-CLI-03 | create client › C-CLI-03 happy path, native mobile app: a reverse-domain custom scheme redirect is accepted | ✅ |  |
| C-CLI-04 | create client › C-CLI-04 happy path, machine to machine: scopes saved, the shown secret mints a token, a wrong one does not | ✅ |  |
| C-CLI-05 | create client › C-CLI-05 required fields empty: inline errors, summary, no request | ✅ |  |
| C-CLI-06 | create client › C-CLI-06 invalid formats: a domain that is not a host, a short display name; no request | ✅ |  |
| C-CLI-07 | create client › C-CLI-07 invalid redirect URIs are refused with their reason, per client type; no request | ✅ |  |
| C-CLI-08 | create client › C-CLI-08 invalid OAuth settings are refused with their reason; no request | ✅ |  |
| C-CLI-09 | create client › C-CLI-09 the console only offers token endpoint auth methods the server accepts | ❌ | [UIX-228](../../../planning/backlog/14-frontend/UIX-228-client-form-offers-mtls-auth-methods-the-server-refuses.md) |
| C-CLI-10 | create client › C-CLI-10 boundaries: name 2/3/50/51, display name 7/8/200/201, domain 2/3/253/254; unicode and whitespace-only | ✅ |  |
| C-CLI-11 | create client › C-CLI-11 a whitespace-only display name is refused | ❌ | [TEN-028](../../../planning/backlog/04-tenancy-clients-setup/TEN-028-client-display-name-accepts-only-spaces.md) |
| C-CLI-12 | create client › C-CLI-12 the name field keeps the letters typed: capitals are lower-cased, not dropped; other symbols are dropped | ❌ | [UIX-223](../../../planning/backlog/14-frontend/UIX-223-slug-inputs-drop-capital-letters.md) |
| C-CLI-13 | create client › C-CLI-13 boundaries saved by the server: 3 and 50 character names, 8 and 200 character display names, 253 character domain | ✅ |  |
| C-CLI-14 | create client › C-CLI-14 the server enforces the same limits as the form (crafted requests) | ✅ |  |
| C-CLI-15 | create client › C-CLI-15 the server refuses a client name outside the lowercase slug the form allows | ❌ | [TEN-027](../../../planning/backlog/04-tenancy-clients-setup/TEN-027-client-name-rules-are-not-enforced-by-the-server.md) |
| C-CLI-16 | create client › C-CLI-16 duplicate name: refused on the field, nothing created | ❌ | [UIX-224](../../../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-CLI-17 | create client › C-CLI-17 duplicates: the server answers 409 for a retyped name; display names may repeat | ✅ |  |
| C-CLI-18 | create client › C-CLI-18 double submit: one POST, one client | ✅ |  |
| C-CLI-19 | create client › C-CLI-19 server error on create: the message is shown, the form keeps its values | ✅ |  |
| C-CLI-20 | create client › C-CLI-20 the client is created but its URIs fail to save: the user is told, and is not left to create a second client | ✅ |  |
| C-CLI-21 | create client › C-CLI-21 the secret survives a failed URI save: a confidential client shows its credentials with the reason | ✅ |  |
| C-CLI-22 | create client › C-CLI-22 refresh mid-form: the browser asks first, nothing is created | ✅ |  |
| C-CLI-23 | create client › C-CLI-23 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST | ✅ |  |
| C-CLI-24 | create client › C-CLI-24 keyboard only: fill the basics and submit without a pointer | ✅ |  |
| C-CLI-25 | create client › C-CLI-25 keyboard only: choosing a client type keeps focus on the field | ❌ | [UIX-235](../../../planning/backlog/14-frontend/UIX-235-client-type-select-loses-focus-after-a-keyboard-choice.md) |
| C-CLI-26 | create client › C-CLI-26 axe scan and raw-key check: the form for each client type, then with errors shown | ✅ |  |
| C-CLI-27 | create client › C-CLI-27 axe scan and raw-key check: the credentials panel shown after creating a confidential client | ✅ |  |
| C-CLI-30 | edit client › C-CLI-30 happy path: change the display name, status, domain, URIs and metadata; the rest is kept | ✅ |  |
| C-CLI-31 | edit client › C-CLI-31 editing a confidential client keeps its secret working | ✅ |  |
| C-CLI-32 | edit client › C-CLI-32 removing a redirect URI in the form removes it from the client | ✅ |  |
| C-CLI-33 | edit client › C-CLI-33 required and boundary rules on edit: empty name and display name, 51-character name; no PUT | ✅ |  |
| C-CLI-34 | edit client › C-CLI-34 renaming onto another client's name: 409 on the field, client unchanged; its own name is no duplicate | ❌ | [UIX-224](../../../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-CLI-35 | edit client › C-CLI-35 saving a client under its own name is not a duplicate | ✅ |  |
| C-CLI-36 | edit client › C-CLI-36 a client changed by someone else after the form loaded is not overwritten: the save answers 409 | ✅ |  |
| C-CLI-37 | edit client › C-CLI-37 double click Update Client: one PUT | ✅ |  |
| C-CLI-38 | edit client › C-CLI-38 server error on update: shown, the edit stays in the form, nothing claims success | ✅ |  |
| C-CLI-39 | edit client › C-CLI-39 server error while saving the URIs of an edit: shown, nothing claims success | ✅ |  |
| C-CLI-40 | edit client › C-CLI-40 an unknown client id shows "Client not found", no crash, no raw keys | ✅ |  |
| C-CLI-41 | edit client › C-CLI-41 a system client's edit form is read-only, and the server refuses the change | ✅ |  |
| C-CLI-42 | edit client › C-CLI-42 back with an unsaved edit asks first; saving, then reloading shows the saved value | ✅ |  |
| C-CLI-43 | edit client › C-CLI-43 refresh with an unsaved edit: the browser asks first and nothing is written | ✅ |  |
| C-CLI-44 | edit client › C-CLI-44 keyboard only: Tab to Display Name, replace, Enter on Update Client | ✅ |  |
| C-CLI-45 | edit client › C-CLI-45 axe scan and raw-key check: the edit form of each client type and the discard dialog | ✅ |  |
| C-CLI-46 | edit client › C-CLI-46 the remove button of a URI row has an accessible name | ❌ | [UIX-229](../../../planning/backlog/14-frontend/UIX-229-uri-row-remove-button-has-no-accessible-name.md) |
| C-CLI-50 | client status and delete › C-CLI-50 deactivate from the row: the dialog explains the effect; toast, badge, saved; the client can no longer sign in | ✅ |  |
| C-CLI-51 | client status and delete › C-CLI-51 activate from the row: toast, saved, the client works again | ✅ |  |
| C-CLI-52 | client status and delete › C-CLI-52 the row menu offers only the actions valid for the client (active, inactive, system) | ✅ |  |
| C-CLI-53 | client status and delete › C-CLI-53 the server refuses what the menu hides: a system client cannot be deactivated or deleted | ✅ |  |
| C-CLI-54 | client status and delete › C-CLI-54 deactivate and activate from the details header | ✅ |  |
| C-CLI-55 | client status and delete › C-CLI-55 status is shown as a translated label, not the raw enum | ✅ |  |
| C-CLI-56 | client status and delete › C-CLI-56 delete from the row: the button waits for the exact name; toast, gone from the list, the API and the token endpoint | ✅ |  |
| C-CLI-57 | client status and delete › C-CLI-57 delete from the details header lands on /clients | ✅ |  |
| C-CLI-58 | client status and delete › C-CLI-58 a deleted client's name can be used again | ✅ |  |
| C-CLI-59 | client status and delete › C-CLI-59 double click on the status confirm: one PUT | ✅ |  |
| C-CLI-60 | client status and delete › C-CLI-60 double click on Delete: one DELETE (row and header) | ✅ |  |
| C-CLI-61 | client status and delete › C-CLI-61 Cancel and Escape send nothing and leave the client as it was | ✅ |  |
| C-CLI-62 | client status and delete › C-CLI-62 server error on status and on delete: shown, nothing claims success, the client stays | ✅ |  |
| C-CLI-63 | client status and delete › C-CLI-63 keyboard only: row menu, Deactivate Client, confirm with the keyboard | ✅ |  |
| C-CLI-64 | client status and delete › C-CLI-64 keyboard only: type the name, Tab to Delete, Enter | ✅ |  |
| C-CLI-65 | client status and delete › C-CLI-65 axe scan and raw-key check: deactivate dialog, delete dialog and the toast | ✅ |  |
| C-CLI-80 | client credentials › C-CLI-80 a confidential client's tab shows its ids and the hashed-secret note, and offers Rotate Secret | ✅ |  |
| C-CLI-81 | client credentials › C-CLI-81 a public client has no secret to rotate | ✅ |  |
| C-CLI-82 | client credentials › C-CLI-82 rotate: the dialog warns, the new secret is shown once, the old one works for the grace period, the new one now | ✅ |  |
| C-CLI-83 | client credentials › C-CLI-83 the new secret can be copied to the clipboard | ✅ |  |
| C-CLI-84 | client credentials › C-CLI-84 the client id and the UUID can be copied | ✅ |  |
| C-CLI-85 | client credentials › C-CLI-85 rotating again retires the earlier secrets: only the newest and the one before it are accepted | ✅ |  |
| C-CLI-86 | client credentials › C-CLI-86 grace period limits: 0 revokes the old secret at once; negative and more than 168 hours are refused | ✅ |  |
| C-CLI-87 | client credentials › C-CLI-87 Cancel and Escape on the rotate dialog send nothing and keep the secret | ✅ |  |
| C-CLI-88 | client credentials › C-CLI-88 server error on rotate: shown, no secret displayed, the old secret still works | ✅ |  |
| C-CLI-89 | client credentials › C-CLI-89 a system client's secret cannot be rotated | ✅ |  |
| C-CLI-90 | client credentials › C-CLI-90 keyboard only: open the dialog, confirm with Enter | ✅ |  |
| C-CLI-91 | client credentials › C-CLI-91 axe scan and raw-key check: the tab, the rotate dialog and the revealed secret | ✅ |  |
| C-CLI-100 | client URIs › C-CLI-100 the URIs tab lists redirect URIs, logout URLs and web origins under their own headings | ✅ |  |
| C-CLI-101 | client URIs › C-CLI-101 a client without URIs shows the empty state | ✅ |  |
| C-CLI-102 | client URIs › C-CLI-102 replace semantics: a type that is sent is replaced, a type that is left out is untouched, an empty list clears it | ✅ |  |
| C-CLI-103 | client URIs › C-CLI-103 one URI at a time: add, change and delete through the URI endpoints; the same URI twice is refused | ✅ |  |
| C-CLI-104 | client URIs › C-CLI-104 length limits: 5 to 2048 characters each, at most 100 per type, no blank entries | ✅ |  |
| C-CLI-105 | client URIs › C-CLI-105 the server applies the same redirect URI rules as the form, per client type | ✅ |  |
| C-CLI-107 | client URIs › C-CLI-107 another tenant's client answers 404 on every URI route, for reads and writes alike | ✅ |  |
| C-CLI-108 | client URIs › C-CLI-108 axe scan and raw-key check: the URIs tab with every kind of URI | ✅ |  |
| C-CLI-120 | client APIs and permissions › C-CLI-120 add an API with two permissions: toast, listed with its permission count, saved | ✅ |  |
| C-CLI-121 | client APIs and permissions › C-CLI-121 add an API without permissions: it is listed with the empty-permissions note | ✅ |  |
| C-CLI-122 | client APIs and permissions › C-CLI-122 no API chosen: Add API cannot be pressed and sends nothing | ✅ |  |
| C-CLI-123 | client APIs and permissions › C-CLI-123 an API already on the client: the server refuses it a second time (409) and the dialog says so | ✅ |  |
| C-CLI-124 | client APIs and permissions › C-CLI-124 double click on Add API: one POST | ❌ | [UIX-226](../../../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-CLI-125 | client APIs and permissions › C-CLI-125 server error on add: shown, nothing claims success, the dialog stays | ✅ |  |
| C-CLI-126 | client APIs and permissions › C-CLI-126 closing the dialog sends nothing | ✅ |  |
| C-CLI-127 | client APIs and permissions › C-CLI-127 add a permission to an API the client already has; remove a permission; remove the API | ✅ |  |
| C-CLI-128 | client APIs and permissions › C-CLI-128 server error on remove: shown, the API stays listed | ✅ |  |
| C-CLI-129 | client APIs and permissions › C-CLI-129 the server only grants permissions the admin holds, and only of the API named | ✅ |  |
| C-CLI-130 | client APIs and permissions › C-CLI-130 another tenant's API cannot be put on this tenant's client | ✅ |  |
| C-CLI-131 | client APIs and permissions › C-CLI-131 keyboard only: open the dialog, pick the API with the keyboard, add | ✅ |  |
| C-CLI-132 | client APIs and permissions › C-CLI-132 axe scan and raw-key check: the tab, the add dialog and the remove dialog | ✅ |  |
| C-CLI-133 | client APIs and permissions › C-CLI-133 the API picker's search finds an API by its name | ❌ | [UIX-231](../../../planning/backlog/14-frontend/UIX-231-add-api-dialog-search-matches-the-uuid-not-the-name.md) |
| C-CLI-134 | client APIs and permissions › C-CLI-134 a permission beyond the first 100 of an API can be found and granted | ❌ | [UIX-225](../../../planning/backlog/14-frontend/UIX-225-assign-dialogs-list-only-the-first-100-rows.md) |
| C-CLI-135 | create client › C-CLI-135 a name differing only by case is the same client: the server refuses it | ❌ | [TEN-027](../../../planning/backlog/04-tenancy-clients-setup/TEN-027-client-name-rules-are-not-enforced-by-the-server.md) |
| C-CLI-140 | client roles › C-CLI-140 assign a role: toast, listed on the tab, saved | ✅ |  |
| C-CLI-141 | client roles › C-CLI-141 nothing ticked: Assign Roles is disabled or says so, and sends nothing; roles already held are not offered | ✅ |  |
| C-CLI-142 | client roles › C-CLI-142 double click on Assign Roles: one POST | ❌ | [UIX-226](../../../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-CLI-143 | client roles › C-CLI-143 server error on assign: shown, the dialog keeps the selection | ✅ |  |
| C-CLI-144 | client roles › C-CLI-144 closing the dialog sends nothing | ✅ |  |
| C-CLI-145 | client roles › C-CLI-145 remove a role from the client: confirm, toast, gone; the role itself is kept | ✅ |  |
| C-CLI-146 | client roles › C-CLI-146 server error on remove: shown, the role stays listed | ✅ |  |
| C-CLI-147 | client roles › C-CLI-147 a role gives the client its permissions: the client can be granted a role, the role cannot be a duplicate | ✅ |  |
| C-CLI-148 | client roles › C-CLI-148 another tenant's role cannot be given to this tenant's client | ✅ |  |
| C-CLI-149 | client roles › C-CLI-149 a role beyond the first 100 can be found and assigned | ❌ | [UIX-225](../../../planning/backlog/14-frontend/UIX-225-assign-dialogs-list-only-the-first-100-rows.md) |
| C-CLI-150 | client roles › C-CLI-150 keyboard only: open the dialog, search, tick, assign | ✅ |  |
| C-CLI-151 | client roles › C-CLI-151 axe scan and raw-key check: the Roles tab and the assign dialog | ❌ | [UIX-234](../../../planning/backlog/14-frontend/UIX-234-role-users-and-client-roles-rows-nest-a-button-inside-a-button.md) |
| C-CLI-155 | client identity providers › C-CLI-155 axe scan and raw-key check: the tab, the editor, the connect and disconnect dialogs | ❌ | [UIX-230](../../../planning/backlog/14-frontend/UIX-230-client-connection-editor-controls-have-no-accessible-name.md) |
| C-CLI-160 | client identity providers › C-CLI-160 the tab lists the built-in provider as the default, with its connection details | ✅ |  |
| C-CLI-161 | client identity providers › C-CLI-161 the built-in connection cannot be disconnected: no menu item, and the server refuses | ✅ |  |
| C-CLI-162 | client identity providers › C-CLI-162 connect a provider: toast, listed, saved; one POST on a double click | ❌ | [UIX-226](../../../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-CLI-163 | client identity providers › C-CLI-163 nothing ticked: Connect sends nothing; a connected provider is not offered again | ✅ |  |
| C-CLI-164 | client identity providers › C-CLI-164 disconnect: the button waits for the provider's name; toast, gone; the provider itself is kept | ✅ |  |
| C-CLI-165 | client identity providers › C-CLI-165 server error on connect and on disconnect: shown, nothing claims success, state unchanged | ✅ |  |
| C-CLI-166 | client identity providers › C-CLI-166 closing the connect dialog or the disconnect confirmation sends nothing | ✅ |  |
| C-CLI-167 | client identity providers › C-CLI-167 Edit Connection: enabled, token exchange and display order are saved; Done closes the editor | ✅ |  |
| C-CLI-168 | client identity providers › C-CLI-168 the connection rules the server holds: a provider twice, a negative display order, an unknown provider, an empty id | ✅ |  |
| C-CLI-169 | client identity providers › C-CLI-169 keyboard only: open Connect provider, tick, connect | ✅ |  |
| C-CLI-170 | clients listing and details › C-CLI-170 search finds a client by name and by display name; a miss shows the empty state | ✅ |  |
| C-CLI-171 | clients listing and details › C-CLI-171 the status filter narrows the list and survives a reload | ✅ |  |
| C-CLI-172 | clients listing and details › C-CLI-172 the client type filter narrows the list to that type | ✅ |  |
| C-CLI-173 | clients listing and details › C-CLI-173 the system filter separates the built-in clients from the ones an operator made | ✅ |  |
| C-CLI-174 | clients listing and details › C-CLI-174 a row opens the details page; back returns to the same filtered list | ✅ |  |
| C-CLI-175 | clients listing and details › C-CLI-175 the overview and header show the client as saved; the OAuth & Tokens tab shows its configuration | ✅ |  |
| C-CLI-176 | clients listing and details › C-CLI-176 the Metadata tab shows the client's extra configuration under catalog headings, never raw keys | ✅ |  |
| C-CLI-177 | clients listing and details › C-CLI-177 the tab in the URL survives a reload | ✅ |  |
| C-CLI-178 | clients listing and details › C-CLI-178 axe scan and raw-key check: the listing, the row menu and every details tab | ✅ |  |
| C-CLI-179 | clients listing and details › C-CLI-179 keyboard only: Tab reaches search, then New Client; Enter opens /clients/create | ✅ |  |
| C-CLI-180 | permission denied for a lesser role › C-CLI-180 a client:read-only admin sees the list but not New Client; /clients/create and /clients/:id/edit are refused | ✅ |  |
| C-CLI-181 | permission denied for a lesser role › C-CLI-181 a client:read-only admin is not offered Edit, status, Delete, Rotate Secret, Add API, Assign Role or Connect provider | ❌ | [UIX-233](../../../planning/backlog/14-frontend/UIX-233-role-and-client-menus-offer-actions-the-role-cannot-perform.md) |
| C-CLI-182 | permission denied for a lesser role › C-CLI-182 writes from a client:read-only session are refused by the server (403), nothing changes | ✅ |  |
| C-CLI-183 | permission denied for a lesser role › C-CLI-183 a user with no client permissions cannot read clients, and the Applications page refuses them | ✅ |  |
| C-CLI-184 | permission denied for a lesser role › C-CLI-184 a lesser admin cannot rotate the secret of a client, and the refusal carries no secret | ✅ |  |
| C-CLI-190 | cross-tenant isolation › C-CLI-190 another tenant's client is not found in this console: details, edit, listing search | ✅ |  |
| C-CLI-191 | cross-tenant isolation › C-CLI-191 the tenant API answers 404 for another tenant's client, for reads and writes alike | ✅ |  |
| C-CLI-192 | cross-tenant isolation › C-CLI-192 creating a client with the name another tenant uses succeeds: uniqueness is per tenant | ✅ |  |
| C-CLI-193 | clients listing and details › C-CLI-193 the search box finds a client by its name even when the display name is different | ❌ | [UIX-232](../../../planning/backlog/14-frontend/UIX-232-client-search-requires-the-term-in-name-and-display-name.md) |

## console/roles

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-ROL-01 | create role › C-ROL-01 happy path: every field, saved as entered | ✅ |  |
| C-ROL-02 | create role › C-ROL-02 required fields empty: inline error, summary, no request | ✅ |  |
| C-ROL-03 | create role › C-ROL-03 the name field only lets slug characters in; what it keeps is lowercase | ❌ | [UIX-223](../../../planning/backlog/14-frontend/UIX-223-slug-inputs-drop-capital-letters.md) |
| C-ROL-04 | create role › C-ROL-04 boundaries: name 2/3/20/21, unicode, whitespace-only; description 100/101 | ✅ |  |
| C-ROL-05 | create role › C-ROL-05 boundaries saved by the server: 3 and 20 character names, 100 character description | ✅ |  |
| C-ROL-06 | create role › C-ROL-06 the server enforces the same limits as the form (crafted requests) | ✅ |  |
| C-ROL-07 | create role › C-ROL-07 duplicate name: refused on the field, nothing created | ❌ | [UIX-224](../../../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-ROL-08 | create role › C-ROL-08 a name differing only by case is the same role: the API refuses it | ✅ |  |
| C-ROL-09 | create role › C-ROL-09 double submit: one POST, one role | ✅ |  |
| C-ROL-10 | create role › C-ROL-10 server error: the message is shown, the form keeps its values | ✅ |  |
| C-ROL-11 | create role › C-ROL-11 refresh mid-form: the browser asks first, nothing is created | ✅ |  |
| C-ROL-12 | create role › C-ROL-12 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST | ✅ |  |
| C-ROL-13 | create role › C-ROL-13 keyboard only: fill the form and submit without a pointer | ✅ |  |
| C-ROL-14 | create role › C-ROL-14 keyboard only: choosing a status keeps focus on the field | ✅ |  |
| C-ROL-15 | create role › C-ROL-15 axe scan and raw-key check: empty form, then with the error shown | ✅ |  |
| C-ROL-20 | edit role › C-ROL-20 happy path: change the description and status, saved | ✅ |  |
| C-ROL-21 | edit role › C-ROL-21 rename: the new name is saved | ✅ |  |
| C-ROL-22 | edit role › C-ROL-22 clear the description: saved empty | ✅ |  |
| C-ROL-23 | edit role › C-ROL-23 required and boundary rules on edit: empty name, 21 characters, 101-character description; no PUT | ✅ |  |
| C-ROL-24 | edit role › C-ROL-24 renaming onto another role's name: 409 on the field, role unchanged | ❌ | [UIX-224](../../../planning/backlog/14-frontend/UIX-224-duplicate-name-409-is-a-toast-only.md) |
| C-ROL-25 | edit role › C-ROL-25 saving a role under its own name is not a duplicate | ✅ |  |
| C-ROL-26 | edit role › C-ROL-26 double click Update Role: one PUT | ✅ |  |
| C-ROL-27 | edit role › C-ROL-27 server error on update: shown, the edit stays in the form | ✅ |  |
| C-ROL-28 | edit role › C-ROL-28 an unknown role id shows "Role not found", no crash, no raw keys | ✅ |  |
| C-ROL-29 | edit role › C-ROL-29 back with an unsaved edit asks first; saving, then reloading shows the saved value | ✅ |  |
| C-ROL-30 | edit role › C-ROL-30 keyboard only: Tab to Description, replace, Enter on Update Role | ✅ |  |
| C-ROL-31 | edit role › C-ROL-31 axe scan and raw-key check: the edit form and the discard dialog | ✅ |  |
| C-ROL-40 | role status and delete › C-ROL-40 deactivate from the row: the dialog explains the effect; toast, badge, saved | ✅ |  |
| C-ROL-41 | role status and delete › C-ROL-41 activate from the row: toast, saved | ✅ |  |
| C-ROL-42 | role status and delete › C-ROL-42 the row menu offers only the actions valid for the role (custom, inactive, default, system) | ✅ |  |
| C-ROL-43 | role status and delete › C-ROL-43 the server refuses what the menu hides: system and default roles cannot be changed, deactivated or deleted | ✅ |  |
| C-ROL-44 | role status and delete › C-ROL-44 deactivate and activate from the details header | ✅ |  |
| C-ROL-45 | role status and delete › C-ROL-45 status is shown as a translated label, not the raw enum | ✅ |  |
| C-ROL-46 | role status and delete › C-ROL-46 delete from the row: the button waits for the exact name; toast, gone from the list and the API | ✅ |  |
| C-ROL-47 | role status and delete › C-ROL-47 delete from the details header lands on /roles | ✅ |  |
| C-ROL-48 | role status and delete › C-ROL-48 deleting a role held by a user takes the access away from the user | ✅ |  |
| C-ROL-49 | role status and delete › C-ROL-49 double click on the status confirm: one PUT | ✅ |  |
| C-ROL-50 | role status and delete › C-ROL-50 double click on Delete: one DELETE (row and header) | ✅ |  |
| C-ROL-51 | role status and delete › C-ROL-51 Cancel and Escape send nothing and leave the role as it was | ✅ |  |
| C-ROL-52 | role status and delete › C-ROL-52 server error on status and on delete: shown, nothing claims success, the role stays | ✅ |  |
| C-ROL-53 | role status and delete › C-ROL-53 keyboard only: row menu, Deactivate, confirm with the keyboard | ✅ |  |
| C-ROL-54 | role status and delete › C-ROL-54 keyboard only: type the name, Tab to Delete, Enter | ✅ |  |
| C-ROL-55 | role status and delete › C-ROL-55 axe scan and raw-key check: deactivate dialog, delete dialog and the toast | ✅ |  |
| C-ROL-56 | role status and delete › C-ROL-56 a deactivated role can no longer be assigned to users, as the dialog promises | ❌ | [IAM-035](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-035-inactive-role-can-still-be-assigned-to-users.md) |
| C-ROL-57 | role status and delete › C-ROL-57 a deactivated role grants nothing: its holder loses the access on the next sign-in | ✅ |  |
| C-ROL-60 | role permissions › C-ROL-60 add two permissions of one API: toast, listed with the API, saved | ✅ |  |
| C-ROL-61 | role permissions › C-ROL-61 nothing ticked: Add Permissions is disabled and no request is sent; Select all ticks every offered permission | ✅ |  |
| C-ROL-62 | role permissions › C-ROL-62 permissions the role already holds are not offered; the search narrows the list | ✅ |  |
| C-ROL-63 | role permissions › C-ROL-63 double click on Add Permissions: one POST | ❌ | [UIX-226](../../../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-ROL-64 | role permissions › C-ROL-64 server error on add: shown, the dialog keeps the selection | ✅ |  |
| C-ROL-65 | role permissions › C-ROL-65 closing the dialog sends nothing, and reopening starts clean | ✅ |  |
| C-ROL-66 | role permissions › C-ROL-66 remove a permission: confirm, toast, gone, the permission itself kept | ✅ |  |
| C-ROL-67 | role permissions › C-ROL-67 server error on remove: shown, the permission stays listed | ✅ |  |
| C-ROL-68 | role permissions › C-ROL-68 cancelling the remove confirmation sends nothing | ✅ |  |
| C-ROL-69 | role permissions › C-ROL-69 the API limits: an empty list, an invalid id and more than 200 ids are refused; adding a held permission again is harmless | ✅ |  |
| C-ROL-70 | role permissions › C-ROL-70 a system role's permissions cannot be changed | ✅ |  |
| C-ROL-71 | role permissions › C-ROL-71 a permission granted to a role reaches the user holding it, and is gone once removed | ✅ |  |
| C-ROL-72 | role permissions › C-ROL-72 keyboard only: open the dialog, pick the API, tick a permission, add | ✅ |  |
| C-ROL-73 | role permissions › C-ROL-73 axe scan and raw-key check: the Permissions tab, the add dialog and the remove dialog | ✅ |  |
| C-ROL-74 | role permissions › C-ROL-74 the API picker of the add dialog has an accessible name | ❌ | [UIX-227](../../../planning/backlog/14-frontend/UIX-227-api-picker-combobox-has-no-accessible-name.md) |
| C-ROL-80 | role users › C-ROL-80 assign a user: toast, listed on the tab, the user holds the role | ✅ |  |
| C-ROL-81 | role users › C-ROL-81 nothing ticked: Assign is disabled; users already in the role are not offered | ✅ |  |
| C-ROL-82 | role users › C-ROL-82 assign two users at once with the keyboard-free path: one POST per user, both hold the role | ✅ |  |
| C-ROL-83 | role users › C-ROL-83 double click on Assign: one POST per user | ❌ | [UIX-226](../../../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-ROL-84 | role users › C-ROL-84 server error on assign: shown, the dialog keeps the selection | ✅ |  |
| C-ROL-85 | role users › C-ROL-85 closing the dialog sends nothing | ✅ |  |
| C-ROL-86 | role users › C-ROL-86 remove a user from the role: confirm, toast, gone; the user and the role are kept | ✅ |  |
| C-ROL-87 | role users › C-ROL-87 server error on remove: shown, the user stays listed | ✅ |  |
| C-ROL-88 | role users › C-ROL-88 Escape on the remove confirmation sends nothing | ✅ |  |
| C-ROL-89 | role users › C-ROL-89 the Users tab only lists holders of this role, and the tab survives a reload | ✅ |  |
| C-ROL-90 | role users › C-ROL-90 keyboard only: open the dialog, search, tick, assign | ✅ |  |
| C-ROL-91 | role users › C-ROL-91 axe scan and raw-key check: the Users tab and the assign dialog | ❌ | [UIX-234](../../../planning/backlog/14-frontend/UIX-234-role-users-and-client-roles-rows-nest-a-button-inside-a-button.md) |
| C-ROL-92 | role users › C-ROL-92 a user beyond the first 100 can be found and assigned | ❌ | [UIX-225](../../../planning/backlog/14-frontend/UIX-225-assign-dialogs-list-only-the-first-100-rows.md) |
| C-ROL-100 | role policies › C-ROL-100 attach a policy: toast, listed, saved, one POST on a double click | ❌ | [UIX-226](../../../planning/backlog/14-frontend/UIX-226-more-dialogs-accept-a-second-click-in-flight.md) |
| C-ROL-101 | role policies › C-ROL-101 nothing chosen: Attach is disabled; an attached policy is not offered again | ✅ |  |
| C-ROL-102 | role policies › C-ROL-102 detach a policy: confirm, toast, gone; the policy itself is kept | ✅ |  |
| C-ROL-103 | role policies › C-ROL-103 server error on attach and on detach: shown, nothing claims success, state unchanged | ✅ |  |
| C-ROL-104 | role policies › C-ROL-104 cancelling the attach dialog or the detach confirmation sends nothing | ✅ |  |
| C-ROL-105 | role policies › C-ROL-105 a system role's policies are read-only: no Attach, no Detach, and the server refuses | ✅ |  |
| C-ROL-106 | role policies › C-ROL-106 a policy row opens the policy and Back returns to the Policies tab | ✅ |  |
| C-ROL-107 | role policies › C-ROL-107 axe scan and raw-key check: the Policies tab, the attach dialog and the detach dialog | ✅ |  |
| C-ROL-120 | roles listing › C-ROL-120 search finds a role by name and by description; a miss shows the empty state | ✅ |  |
| C-ROL-121 | roles listing › C-ROL-121 the status filter narrows the list and survives a reload | ✅ |  |
| C-ROL-122 | roles listing › C-ROL-122 a row opens the details page; back returns to the same filtered list | ✅ |  |
| C-ROL-123 | roles listing › C-ROL-123 the system and default roles are marked, and the details header says so | ✅ |  |
| C-ROL-124 | roles listing › C-ROL-124 a system role's edit form is read-only: the name is disabled and Update Role cannot be pressed | ✅ |  |
| C-ROL-125 | roles listing › C-ROL-125 the details header of a system role hides Edit and the actions menu | ✅ |  |
| C-ROL-126 | roles listing › C-ROL-126 axe scan and raw-key check: the listing, the row menu and every details tab | ✅ |  |
| C-ROL-127 | roles listing › C-ROL-127 keyboard only: Tab reaches search, then New Role; Enter opens /roles/create | ✅ |  |
| C-ROL-130 | permission denied for a lesser role › C-ROL-130 a role:read-only admin sees the list but not New Role; /roles/create and /roles/:id/edit are refused | ✅ |  |
| C-ROL-131 | permission denied for a lesser role › C-ROL-131 a role:read-only admin is not offered Edit, status, Delete, Add Permission, Add Users or Attach policy | ❌ | [UIX-233](../../../planning/backlog/14-frontend/UIX-233-role-and-client-menus-offer-actions-the-role-cannot-perform.md) |
| C-ROL-132 | permission denied for a lesser role › C-ROL-132 writes from a role:read-only session are refused by the server (403), nothing changes | ✅ |  |
| C-ROL-133 | permission denied for a lesser role › C-ROL-133 a user with no role permissions at all cannot read roles either | ✅ |  |
| C-ROL-134 | permission denied for a lesser role › C-ROL-134 a lesser admin cannot grant themselves a role or a permission | ✅ |  |
| C-ROL-140 | cross-tenant isolation › C-ROL-140 another tenant's role is not found in this console: details, edit, listing search | ✅ |  |
| C-ROL-141 | cross-tenant isolation › C-ROL-141 the tenant API answers 404 for another tenant's role, for reads and writes alike | ✅ |  |
| C-ROL-142 | cross-tenant isolation › C-ROL-142 another tenant's permission and policy cannot be put on this tenant's role | ✅ |  |
| C-ROL-143 | cross-tenant isolation › C-ROL-143 creating a role with the name another tenant uses succeeds: uniqueness is per tenant | ✅ |  |

The Playwright HTML report for this run is [`html/index.html`](html/index.html) (open it with `npx playwright show-report <dir>/html`).
