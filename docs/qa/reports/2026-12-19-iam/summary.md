# QA report

Generated 2026-12-19T04:11:56.694Z by `npm run qa:report` (web/e2e). Run status: **passed**.

Outcomes: ✅ pass, ❌ known bug (fails on a filed ticket, `knownBug()`), 💥 unexpected failure, ⚠️ flaky (passed on retry), ❓ a known-bug case that now passes (update the ticket), ⏭️ skipped.

| Area | Cases | ✅ Pass | ❌ Known bug | 💥 Fail | ⚠️ Flaky | ❓ Fixed? | ⏭️ Skipped |
|---|---|---|---|---|---|---|---|
| console/apis | 90 | 75 | 15 | 0 | 0 | 0 | 0 |
| console/permissions | 37 | 29 | 8 | 0 | 0 | 0 | 0 |
| console/policies | 106 | 90 | 16 | 0 | 0 | 0 | 0 |
| console/services | 80 | 70 | 10 | 0 | 0 | 0 | 0 |
| **Total** | 313 | 264 | 49 | 0 | 0 | 0 | 0 |

## Tickets filed from these cases

- [IAM-036](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-036-api-name-rules-not-enforced-by-server.md) — POST /apis accepts names with capitals, spaces and punctuation that the console form forbids
- [IAM-037](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-037-policy-document-accepts-empty-action-and-resource-strings.md) — the server stores a statement whose action or resource is an empty string
- [IAM-038](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-038-policy-name-unique-regardless-of-version.md) — the unique index answers a generic 409 that no field can show when the other policy has another version
- [IAM-039](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-039-policy-whitespace-version-returns-500.md) — a whitespace-only version passes validation and fails the table check: the API answers 500
- [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) — the server counts bytes, so 255 multi-byte characters are refused although the form allows them
- [IAM-041](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-041-service-name-rules-not-enforced-by-server.md) — a service whose name differs only by case from an existing one is accepted
- [TEN-028](../../../planning/backlog/README.md) — a display name of only spaces passes the form and the server, so the API is saved with a blank name (same bug as the client display name)
- [UIX-223](../../../planning/backlog/README.md) — the slug input drops capital letters instead of lowercasing them
- [UIX-224](../../../planning/backlog/README.md) — a duplicate-name 409 is shown only as a toast, not on the Service Name field
- [UIX-226](../../../planning/backlog/README.md) — assign dialogs accept a second click while the request is in flight
- [UIX-233](../../../planning/backlog/README.md) — service row menu, details header and Policies tab offer write actions the caller's role cannot perform
- [UIX-234](../../../planning/backlog/README.md) — a list row is role=button and nests the row-menu button (axe nested-interactive)
- [UIX-236](../../../planning/backlog/14-frontend/UIX-236-dialog-close-drops-focus-to-body.md) — closing the Add Permission dialog leaves focus on the body, not on New Permission
- [UIX-237](../../../planning/backlog/14-frontend/UIX-237-multi-field-listing-search-requires-every-field-to-match.md) — the listing search finds a service only when the term is in its name, display name, description and version
- [UIX-238](../../../planning/backlog/14-frontend/UIX-238-permission-dialog-keeps-abandoned-values.md) — the Add Permission dialog still holds the values typed before Cancel
- [UIX-239](../../../planning/backlog/14-frontend/UIX-239-policy-form-keeps-submitted-values-after-back.md) — Back after a successful create shows the create form still filled with the submitted policy
- [UIX-240](../../../planning/backlog/14-frontend/UIX-240-policy-history-tab-hides-the-change-reason.md) — the history list and the version dialog never show the change reason the edit form collects
- [UIX-241](../../../planning/backlog/14-frontend/UIX-241-policy-statement-effect-select-and-remove-buttons-have-no-name.md) — the statement Effect select and the entry remove buttons have no accessible name
- [UIX-242](../../../planning/backlog/14-frontend/UIX-242-policy-statement-entry-errors-not-shown.md) — an empty resource or action entry is counted in the summary but shows no message and no invalid state
- [UIX-243](../../../planning/backlog/14-frontend/UIX-243-searchable-select-loses-the-selected-label.md) — the picker shows "Select API" again once the search is cleared, when the API is outside the first 20
- [UIX-244](../../../planning/backlog/14-frontend/UIX-244-toast-nested-validation-details-render-object-object.md) — a nested document validation error is toasted as "Validation failed: Document [object Object]"

## console/apis

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| — | apis listing › C-API-100b the search box finds an API by its name alone, and by its display name alone | ❌ | [UIX-237](../../../planning/backlog/14-frontend/UIX-237-multi-field-listing-search-requires-every-field-to-match.md) |
| C-API-01 | create api › C-API-01 happy path: every field, saved as entered, no access-token switch on create | ✅ |  |
| C-API-02 | create api › C-API-02 an empty Identifier is generated by the server (urn) | ✅ |  |
| C-API-03 | create api › C-API-03 required fields empty: inline errors, summary, no request | ✅ |  |
| C-API-04 | create api › C-API-04 invalid identifiers: http, ftp, fragment, padded, bare urn, free text | ✅ |  |
| C-API-05 | create api › C-API-05 the API name field keeps lowercase letters, digits and hyphens | ❌ | [UIX-223](../../../planning/backlog/README.md) |
| C-API-06 | create api › C-API-06 boundaries: name 2/3/50/51, display name 2/3/50/51, description 200/201, identifier 255/256 | ✅ |  |
| C-API-07 | create api › C-API-07 boundaries saved by the server: 3 and 50 character names and display names, 200 character description, 255 character identifier | ✅ |  |
| C-API-08 | create api › C-API-08 the server refuses what the client refuses: 51 characters, 201 characters, bad identifier | ✅ |  |
| C-API-09 | create api › C-API-09 the server enforces the slug rule on the API name (lowercase letters, digits, hyphens) | ❌ | [IAM-036](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-036-api-name-rules-not-enforced-by-server.md) |
| C-API-10 | create api › C-API-10 a display name of only spaces is refused | ❌ | [TEN-028](../../../planning/backlog/README.md) |
| C-API-11 | create api › C-API-11 duplicate name: refused on the field, still one API | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-API-12 | create api › C-API-12 duplicate identifier: refused on the Identifier field (identifiers are unique across tenants) | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-API-13 | create api › C-API-13 double submit: one POST, one API | ✅ |  |
| C-API-14 | create api › C-API-14 server error: the message is shown, the form keeps its values | ✅ |  |
| C-API-15 | create api › C-API-15 refresh mid-form: the browser asks first, nothing is created | ✅ |  |
| C-API-16 | create api › C-API-16 Cancel mid-form: "Discard changes?" keeps or drops the edit; Back after create sends nothing | ✅ |  |
| C-API-17 | create api › C-API-17 keyboard only: Tab through the fields, pick the service and submit with Enter | ✅ |  |
| C-API-18 | create api › C-API-18 axe scan and raw-key check: empty form, every error, the service list | ✅ |  |
| C-API-19 | create api › C-API-19 an inactive API created in the console is listed as inactive and keeps its service | ✅ |  |
| C-API-20 | create api › C-API-20 the chosen service stays named in the Service field after the list closes | ❌ | [UIX-243](../../../planning/backlog/14-frontend/UIX-243-searchable-select-loses-the-selected-label.md) |
| C-API-21 | create api › C-API-21 a 50 character display name and 200 character description of multi-byte letters pass the form and the server | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-API-22 | create api › C-API-22 Back after a successful create shows an empty create form | ❌ | [UIX-239](../../../planning/backlog/14-frontend/UIX-239-policy-form-keeps-submitted-values-after-back.md) |
| C-API-30 | edit api › C-API-30 happy path from the details header: edit fields, service, status and the token switch; saved as entered | ✅ |  |
| C-API-31 | edit api › C-API-31 the Identifier is read-only on edit and is not changed by an edit | ✅ |  |
| C-API-32 | edit api › C-API-32 the server ignores an identifier sent on update | ✅ |  |
| C-API-33 | edit api › C-API-33 required fields cleared: inline errors, summary, no request | ✅ |  |
| C-API-34 | edit api › C-API-34 boundaries on edit: name 2 and 51, display name 51, description 201 | ✅ |  |
| C-API-35 | edit api › C-API-35 renaming to a name another API holds is refused on the field; the API is unchanged | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-API-36 | edit api › C-API-36 double click Update API: one PUT | ✅ |  |
| C-API-37 | edit api › C-API-37 server error on update: error toast, the edit stays in the form | ✅ |  |
| C-API-38 | edit api › C-API-38 unknown and malformed ids show "API not found", no raw keys | ✅ |  |
| C-API-39 | edit api › C-API-39 Back with an unsaved edit asks first; Keep editing keeps it; after saving, Cancel leaves without a prompt; reload keeps the saved value | ✅ |  |
| C-API-40 | edit api › C-API-40 keyboard only: Tab to Display Name, replace, Enter saves | ✅ |  |
| C-API-41 | edit api › C-API-41 axe scan and raw-key check: the edit form, with errors, and the discard dialog | ✅ |  |
| C-API-42 | edit api › C-API-42 a system API: form is read-only, no Edit on its header, no actions in its row menu | ✅ |  |
| C-API-50 | api status › C-API-50 deactivate from the list row: dialog, toast, badge, saved; then activate from the details header | ✅ |  |
| C-API-51 | api status › C-API-51 menus offer only the valid transition; a system API offers none | ✅ |  |
| C-API-52 | api status › C-API-52 double click on the confirm: one PUT | ✅ |  |
| C-API-53 | api status › C-API-53 Cancel and Escape send nothing and leave the status | ✅ |  |
| C-API-54 | api status › C-API-54 server error: error toast, no success toast, the status is unchanged | ✅ |  |
| C-API-55 | api status › C-API-55 keyboard only: row menu, Deactivate API, confirm with Enter | ✅ |  |
| C-API-56 | api status › C-API-56 axe scan and raw-key check: the status dialog and the toast | ✅ |  |
| C-API-57 | api status › C-API-57 the server refuses an unknown status and a system API status change | ✅ |  |
| C-API-60 | delete api › C-API-60 from the details page: type-to-confirm (wrong name keeps Delete disabled), toast, list, 404; its permissions go with it | ✅ |  |
| C-API-61 | delete api › C-API-61 from the list row; the API is gone from the list | ✅ |  |
| C-API-62 | delete api › C-API-62 double click on Delete: one DELETE | ✅ |  |
| C-API-63 | delete api › C-API-63 Cancel after typing the name sends nothing | ✅ |  |
| C-API-64 | delete api › C-API-64 server error: error toast, still on the details page | ✅ |  |
| C-API-65 | delete api › C-API-65 keyboard only: type the name, Tab to Delete, Enter | ✅ |  |
| C-API-66 | delete api › C-API-66 axe scan and raw-key check: the delete dialog | ✅ |  |
| C-API-67 | delete api › C-API-67 the server refuses to delete a system API | ✅ |  |
| C-API-70 | api permissions › C-API-70 add a permission: saved as entered, listed on the tab, owned by the API | ✅ |  |
| C-API-71 | api permissions › C-API-71 edit a permission: the dialog is pre-filled; name, description and status are saved | ✅ |  |
| C-API-72 | api permissions › C-API-72 delete a permission: type-to-confirm its name, toast, gone from the tab and the API | ✅ |  |
| C-API-73 | api permissions › C-API-73 required fields empty: inline errors, no request | ✅ |  |
| C-API-74 | api permissions › C-API-74 invalid names: capitals, no colon, empty segment, spaces, double separators | ✅ |  |
| C-API-75 | api permissions › C-API-75 a name the form accepts but the server refuses (5 segments, reserved namespace) is explained on the field | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-API-76 | api permissions › C-API-76 boundaries: name 2/3/50/51, description 200/201 | ✅ |  |
| C-API-77 | api permissions › C-API-77 boundaries saved by the server: 3 and 50 character names, a 200 character description | ✅ |  |
| C-API-78 | api permissions › C-API-78 the server refuses names and descriptions beyond the limits and a system namespace | ✅ |  |
| C-API-79 | api permissions › C-API-79 the form requires a description, the server does not | ✅ |  |
| C-API-80 | api permissions › C-API-80 a name another permission of the same API holds is refused on the field, nothing is created | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-API-81 | api permissions › C-API-81 permission names are unique per service: refused in a sibling API, allowed in another service; renaming onto a sibling is refused | ✅ |  |
| C-API-82 | api permissions › C-API-82 double click on Create Permission, Update Permission: one write each | ✅ |  |
| C-API-83 | api permissions › C-API-83 double click on Update Permission: one PUT | ✅ |  |
| C-API-84 | api permissions › C-API-84 double click on the delete confirm: one DELETE | ✅ |  |
| C-API-85 | api permissions › C-API-85 server error on create, update and delete: error toast, the dialog keeps its values, nothing claims success | ✅ |  |
| C-API-86 | api permissions › C-API-86 Cancel and Escape drop an edit and send nothing; the tab survives a reload | ✅ |  |
| C-API-87 | api permissions › C-API-87 keyboard only: open the dialog, fill it, Enter creates; Delete from the row menu | ✅ |  |
| C-API-88 | api permissions › C-API-88 after the Add Permission dialog closes, focus returns to the button that opened it | ❌ | [UIX-236](../../../planning/backlog/14-frontend/UIX-236-dialog-close-drops-focus-to-body.md) |
| C-API-89 | api permissions › C-API-89 axe scan and raw-key check: the tab, the add and edit dialogs with errors, the delete dialog | ✅ |  |
| C-API-90 | api permissions › C-API-90 a system permission offers no Edit or Delete, and the server refuses both | ✅ |  |
| C-API-91 | api permissions › C-API-91 reopening Add Permission after Cancel starts with an empty form | ❌ | [UIX-238](../../../planning/backlog/14-frontend/UIX-238-permission-dialog-keeps-abandoned-values.md) |
| C-API-100 | apis listing › C-API-100 the listing shows the API, its service and status | ✅ |  |
| C-API-101 | apis listing › C-API-101 a miss shows the empty state, with no raw keys | ✅ |  |
| C-API-102 | apis listing › C-API-102 the Status and Type filters narrow the list and survive a reload | ✅ |  |
| C-API-103 | apis listing › C-API-103 a row opens the details page (header, type, Permissions tab); Back returns to the same filtered list | ✅ |  |
| C-API-104 | apis listing › C-API-104 the details header of a system API says so | ✅ |  |
| C-API-105 | apis listing › C-API-105 axe scan and raw-key check: the listing, its filter popover and row menu, and the details page | ✅ |  |
| C-API-106 | apis listing › C-API-106 keyboard only: Tab from the search to New API, Enter opens /apis/create | ✅ |  |
| C-API-110 | permission denied for a lesser role › C-API-110 an api:read-only admin sees the list, but /apis/create and /apis/:id/edit are refused | ✅ |  |
| C-API-111 | permission denied for a lesser role › C-API-111 an api:read-only admin is not offered Edit, status, Delete, Add Permission or permission row actions | ❌ | [UIX-233](../../../planning/backlog/README.md) |
| C-API-112 | permission denied for a lesser role › C-API-112 the lesser admin's browser cannot write: every API and permission write answers 403 and nothing changes | ✅ |  |
| C-API-113 | permission denied for a lesser role › C-API-113 a user with no api, service or policy read permission is refused the APIs area and its reads | ✅ |  |
| C-API-114 | permission denied for a lesser role › C-API-114 write permissions without step-up are not the point: an api:create-only admin can create but not update or delete | ✅ |  |
| C-API-120 | cross-tenant isolation › C-API-120 another tenant's API is "API not found" on details and edit, and absent from the list | ✅ |  |
| C-API-121 | cross-tenant isolation › C-API-121 the browser cannot read or change another tenant's API or permission: every request answers 404 | ✅ |  |
| C-API-122 | cross-tenant isolation › C-API-122 uniqueness is per tenant for names and permission names, and global for identifiers | ✅ |  |
| C-API-123 | cross-tenant isolation › C-API-123 the service picker of the create form never offers another tenant's service | ✅ |  |

## console/permissions

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-PRM-01 | add permission › C-PRM-01 happy path: API, name, description, saved as entered and with its API | ✅ |  |
| C-PRM-02 | add permission › C-PRM-02 a permission created as Inactive is saved inactive | ✅ |  |
| C-PRM-03 | add permission › C-PRM-03 required fields empty: an error on API, Permission Name and Description, no request | ✅ |  |
| C-PRM-04 | add permission › C-PRM-04 invalid names: capitals, no colon, empty segments, spaces, other characters | ✅ |  |
| C-PRM-05 | add permission › C-PRM-05 a five-segment name passes the form but the server refuses it: the refusal is shown on the Permission Name field | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-PRM-06 | add permission › C-PRM-06 a reserved namespace (tenant:delete) is refused by the server and shown on the Permission Name field | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-PRM-07 | add permission › C-PRM-07 boundaries in the form: name 2/3/50/51, description 200/201, whitespace-only and padded values | ✅ |  |
| C-PRM-08 | add permission › C-PRM-08 boundaries saved by the server: 3 and 50 character names, a 200 character description | ✅ |  |
| C-PRM-09 | add permission › C-PRM-09 a name the same service already uses is refused on the Permission Name field (409), whichever of its APIs holds it | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-PRM-10 | add permission › C-PRM-10 the same name under another service is allowed: uniqueness is per service | ✅ |  |
| C-PRM-11 | add permission › C-PRM-11 double click Create Permission: exactly one POST, one permission | ✅ |  |
| C-PRM-12 | add permission › C-PRM-12 the POST answers 500: error toast, the dialog keeps its values and can be submitted again | ✅ |  |
| C-PRM-13 | add permission › C-PRM-13 a real 4xx (reserved namespace) is explained to the user and keeps the dialog and its values | ✅ |  |
| C-PRM-14 | add permission › C-PRM-14 Cancel, Escape and a reload write nothing; the dialog reopens empty; Back after a create sends no second POST | ✅ |  |
| C-PRM-15 | add permission › C-PRM-15 keyboard only: open the dialog, pick the API, type the fields, submit with Enter | ✅ |  |
| C-PRM-16 | add permission › C-PRM-16 axe scan and raw-key check: the empty dialog, the open API picker, the field errors and the toast | ✅ |  |
| C-PRM-17 | add permission › C-PRM-17 the API picked from the search stays visible in the picker | ❌ | [UIX-243](../../../planning/backlog/14-frontend/UIX-243-searchable-select-loses-the-selected-label.md) |
| C-PRM-18 | add permission › C-PRM-18 a description of 200 multi-byte characters passes the form and is saved by the server | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-PRM-20 | permissions listing › C-PRM-20 search finds a permission by its name alone; a miss shows the empty state | ❌ | [UIX-237](../../../planning/backlog/14-frontend/UIX-237-multi-field-listing-search-requires-every-field-to-match.md) |
| C-PRM-21 | permissions listing › C-PRM-21 the status and type filters narrow the list and survive a reload | ✅ |  |
| C-PRM-22 | permissions listing › C-PRM-22 the columns: description, API display name, status badge; system permissions are marked System | ✅ |  |
| C-PRM-23 | permissions listing › C-PRM-23 a row is not a link: clicking it stays on the listing (there is no permission details page) | ✅ |  |
| C-PRM-24 | permissions listing › C-PRM-24 axe scan and raw-key check: the listing, the filter menu and the empty state | ✅ |  |
| C-PRM-25 | permissions listing › C-PRM-25 keyboard only: Tab from search reaches New Permission; Enter opens the dialog and Escape closes it, returning focus | ❌ | [UIX-236](../../../planning/backlog/14-frontend/UIX-236-dialog-close-drops-focus-to-body.md) |
| C-PRM-26 | permissions listing › C-PRM-26 the sort and the search survive a reload and Back from another page | ✅ |  |
| C-PRM-30 | permission denied for a lesser role › C-PRM-30 a permission:read-only admin sees the list but is not offered New Permission | ❌ | [UIX-233](../../../planning/backlog/README.md) |
| C-PRM-31 | permission denied for a lesser role › C-PRM-31 every write from a permission:read-only session is refused by the server (403), nothing changes | ✅ |  |
| C-PRM-32 | permission denied for a lesser role › C-PRM-32 an admin without permission:read gets "You don't have access" on /permissions and a 403 from the API | ✅ |  |
| C-PRM-33 | permission denied for a lesser role › C-PRM-33 an admin who may create permissions cannot mint a reserved one (tenant:delete) or grant themselves access | ✅ |  |
| C-PRM-34 | permission denied for a lesser role › C-PRM-34 a permission cannot be renamed into a reserved namespace, nor given an over-long or malformed name | ✅ |  |
| C-PRM-35 | permission denied for a lesser role › C-PRM-35 system permissions cannot be edited, deactivated or deleted | ✅ |  |
| C-PRM-36 | permission lifecycle behind the listing › C-PRM-36 status, edit and delete through the API show up in the listing (the console edits permissions on the API details page) | ✅ |  |
| C-PRM-40 | cross-tenant isolation › C-PRM-40 another tenant's permission is absent from the listing and its search | ✅ |  |
| C-PRM-41 | cross-tenant isolation › C-PRM-41 the API answers 404 for another tenant's permission, for reads and writes alike, and for its API on create | ✅ |  |
| C-PRM-42 | cross-tenant isolation › C-PRM-42 the same permission name can exist in another tenant: uniqueness is per tenant | ✅ |  |
| C-PRM-43 | cross-tenant isolation › C-PRM-43 the API picker offers only this tenant's APIs | ✅ |  |
| C-PRM-50 | page-level scans › C-PRM-50 axe scan and raw-key check on /permissions as a read-only admin | ✅ |  |

## console/policies

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-POL-01 | create policy › C-POL-01 happy path: every field and two statements, saved as entered | ✅ |  |
| C-POL-02 | create policy › C-POL-02 required fields empty: name and version error inline, summary counts them, no request | ✅ |  |
| C-POL-03 | create policy › C-POL-03 an empty action or resource entry names its field: message and aria-invalid, no request | ❌ | [UIX-242](../../../planning/backlog/14-frontend/UIX-242-policy-statement-entry-errors-not-shown.md) |
| C-POL-04 | create policy › C-POL-04 invalid formats: name charset, statement id charset; no request | ✅ |  |
| C-POL-05 | create policy › C-POL-05 boundaries: name 2/3/150/151, unicode, whitespace; version 20/21; description 500/501; sid 128/129 | ✅ |  |
| C-POL-06 | create policy › C-POL-06 boundaries saved by the server: 3 and 150 character names, 20 character version, 500 character description, 128 character sid | ✅ |  |
| C-POL-07 | create policy › C-POL-07 duplicate name and version: refused on a field with a 409, nothing created | ✅ |  |
| C-POL-08 | create policy › C-POL-08 the name is unique per tenant whatever the version: the same name with another version is refused on the Name field | ❌ | [IAM-038](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-038-policy-name-unique-regardless-of-version.md) |
| C-POL-09 | create policy › C-POL-09 double submit: one POST, one policy | ✅ |  |
| C-POL-10 | create policy › C-POL-10 server error: the message is shown, the form keeps its values and is re-enabled | ✅ |  |
| C-POL-11 | create policy › C-POL-11 a rule only the server enforces (an action with a space) is shown to the user and nothing is saved | ❌ | [UIX-244](../../../planning/backlog/14-frontend/UIX-244-toast-nested-validation-details-render-object-object.md) |
| C-POL-12 | create policy › C-POL-12 a malformed MRN resource is refused by the server with its reason; nothing is saved | ❌ | [UIX-244](../../../planning/backlog/14-frontend/UIX-244-toast-nested-validation-details-render-object-object.md) |
| C-POL-13 | create policy › C-POL-13 reload mid-form asks first and writes nothing; Cancel/Back with edits prompts, Keep editing keeps them | ✅ |  |
| C-POL-14 | create policy › C-POL-14 browser Back after a create sends no second POST and shows an empty form | ❌ | [UIX-239](../../../planning/backlog/14-frontend/UIX-239-policy-form-keeps-submitted-values-after-back.md) |
| C-POL-15 | create policy › C-POL-15 keyboard only: Tab through name, version, description, status and the statement, Enter submits | ✅ |  |
| C-POL-16 | create policy › C-POL-16 keyboard only: Add Statement and Add Resource work with Enter, and Effect changes with the arrow keys | ✅ |  |
| C-POL-17 | create policy › C-POL-17 axe scan and raw-key check: the empty form, then with every error shown | ❌ | [UIX-241](../../../planning/backlog/14-frontend/UIX-241-policy-statement-effect-select-and-remove-buttons-have-no-name.md) |
| C-POL-20 | policy statement editor › C-POL-20 add and remove statements, resources and actions: Remove only offered while more than one remains | ✅ |  |
| C-POL-21 | policy statement editor › C-POL-21 the effect select offers Allow and Deny, and Deny is what is saved | ✅ |  |
| C-POL-22 | policy statement editor › C-POL-22 the statement id is optional: left blank it is omitted from the saved document, not saved as "" | ✅ |  |
| C-POL-23 | policy statement editor › C-POL-23 a statement with several resources and actions renders every entry in the editor after a reload of the edit form | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.01 create refuses unknown effect with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.02 create refuses missing effect with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.03 create refuses empty actions with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.04 create refuses empty action string with a 400 and its reason; nothing is saved | ❌ | [IAM-037](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-037-policy-document-accepts-empty-action-and-resource-strings.md) |
| C-POL-24 | server document validation (API) › C-POL-24.05 create refuses empty resource string with a 400 and its reason; nothing is saved | ❌ | [IAM-037](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-037-policy-document-accepts-empty-action-and-resource-strings.md) |
| C-POL-24 | server document validation (API) › C-POL-24.06 create refuses action with a space with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.07 create refuses empty resources with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.08 create refuses malformed MRN (too few parts) with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.09 create refuses malformed MRN (empty segment name) with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.10 create refuses wrong document version with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.11 create refuses missing document version with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.12 create refuses no statements with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.13 create refuses unknown key (condition) with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.14 create refuses unknown top-level key with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.15 create refuses JSON that is not an object with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.16 create refuses JSON array with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.17 create refuses statement id with a space with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.18 create refuses statement id of 129 characters with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.19 create refuses 101 statements with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.20 create refuses 101 actions with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-24 | server document validation (API) › C-POL-24.21 create refuses a document over 64 KiB with a 400 and its reason; nothing is saved | ✅ |  |
| C-POL-25 | server document validation (API) › C-POL-25 the same rules apply to an update: a bad document is refused and the policy and its history stay as they were | ✅ |  |
| C-POL-26 | server document validation (API) › C-POL-26 100 statements, 100 actions and a 128 character statement id are accepted | ✅ |  |
| C-POL-27 | server document validation (API) › C-POL-27 name, version, status and description rules hold on the API: each failing field is named in one 400 | ✅ |  |
| C-POL-27 | server document validation (API) › C-POL-27.1 a whitespace-only version is refused with a 400 on create and update, not a 500 | ❌ | [IAM-039](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-039-policy-whitespace-version-returns-500.md) |
| C-POL-28 | server document validation (API) › C-POL-28 multi-byte text counts as characters: a 500 character description of é is accepted | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-POL-29 | server document validation (API) › C-POL-29 the editor sends no request for a statement it can see is invalid, and the API is the only place a malformed MRN is caught | ✅ |  |
| C-POL-40 | edit policy › C-POL-40 happy path: change every field and the statements; the update is saved and the previous document goes to history with the reason | ✅ |  |
| C-POL-41 | edit policy › C-POL-41 every update adds one history entry; an update without a reason stores none | ✅ |  |
| C-POL-42 | edit policy › C-POL-42 the History tab lists each version and View shows that version's document | ✅ |  |
| C-POL-43 | edit policy › C-POL-43 the History tab shows the reason given for the change | ❌ | [UIX-240](../../../planning/backlog/14-frontend/UIX-240-policy-history-tab-hides-the-change-reason.md) |
| C-POL-44 | edit policy › C-POL-44 required fields cleared: name and version errors, no PUT; the name keeps its saved value after Cancel | ✅ |  |
| C-POL-45 | edit policy › C-POL-45 formats and boundaries on edit: 151 character name, uppercase, 21 character version, 501 character description, bad sid | ✅ |  |
| C-POL-46 | edit policy › C-POL-46 renaming onto another policy's name is refused on the Name field; the policy is unchanged | ❌ | [IAM-038](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-038-policy-name-unique-regardless-of-version.md) |
| C-POL-47 | edit policy › C-POL-47 double submit: one PUT, one history entry | ✅ |  |
| C-POL-48 | edit policy › C-POL-48 server error: the edit stays in the form, the policy is unchanged, the button is re-enabled | ✅ |  |
| C-POL-49 | edit policy › C-POL-49 a real 4xx: the server refuses an action with a space and the form keeps the edit | ✅ |  |
| C-POL-50 | edit policy › C-POL-50 an unknown policy id shows "Policy not found" with a way back | ✅ |  |
| C-POL-51 | edit policy › C-POL-51 reload with an unsaved edit asks first; Back prompts, Keep editing keeps it, a typed change reason alone counts as an edit | ✅ |  |
| C-POL-52 | edit policy › C-POL-52 keyboard only: Tab from the description to the action field, edit it and submit with Enter | ✅ |  |
| C-POL-53 | edit policy › C-POL-53 axe scan and raw-key check: the edit form, the discard dialog | ❌ | [UIX-241](../../../planning/backlog/14-frontend/UIX-241-policy-statement-effect-select-and-remove-buttons-have-no-name.md) |
| C-POL-54 | system policies › C-POL-54 a system policy's edit form is read-only: the name is disabled, Update Policy cannot be pressed, the warning shows | ✅ |  |
| C-POL-55 | system policies › C-POL-55 a system policy cannot be changed, deactivated or deleted through the API either | ✅ |  |
| C-POL-56 | system policies › C-POL-56 the details of a system policy hide Edit and the actions menu and say it is a system policy | ✅ |  |
| C-POL-60 | policy status › C-POL-60 deactivate from the list row: red confirm explains the effect, toast, saved | ✅ |  |
| C-POL-61 | policy status › C-POL-61 activate from the details header, then deactivate again: each saved, the menu offers only the other status | ✅ |  |
| C-POL-62 | policy status › C-POL-62 a deactivated policy no longer governs the service it is applied to; reactivated, it does again | ✅ |  |
| C-POL-63 | policy status › C-POL-63 double click on the confirm: one PUT | ✅ |  |
| C-POL-64 | policy status › C-POL-64 Cancel and Escape send nothing and leave the status | ✅ |  |
| C-POL-65 | policy status › C-POL-65 server error: error toast, no success claimed, the policy stays active | ✅ |  |
| C-POL-66 | policy status › C-POL-66 keyboard only: row menu → Deactivate Policy → Enter on the confirm | ✅ |  |
| C-POL-67 | policy status › C-POL-67 axe scan and raw-key check: both confirm dialogs and the toast | ✅ |  |
| C-POL-68 | policy status › C-POL-68 the row menu offers only the valid transition and no write for a system policy | ✅ |  |
| C-POL-70 | delete policy › C-POL-70 from the details page: type-to-confirm, toast, back on the list, gone from the API | ✅ |  |
| C-POL-71 | delete policy › C-POL-71 from the list row: the row disappears | ✅ |  |
| C-POL-72 | delete policy › C-POL-72 deleting a policy applied to a service and attached to a role detaches it: the service and role remain | ✅ |  |
| C-POL-73 | delete policy › C-POL-73 double click on Delete: one DELETE | ✅ |  |
| C-POL-74 | delete policy › C-POL-74 Cancel after typing the name sends nothing; the policy is still there | ✅ |  |
| C-POL-75 | delete policy › C-POL-75 server error: error toast, still on the details page, the policy remains | ✅ |  |
| C-POL-76 | delete policy › C-POL-76 keyboard only: type the name, Tab to Delete, Enter | ✅ |  |
| C-POL-77 | delete policy › C-POL-77 axe scan and raw-key check: the delete dialog | ✅ |  |
| C-POL-80 | policies listing › C-POL-80 search finds a policy by its name; a miss shows the empty state | ❌ | [UIX-237](../../../planning/backlog/14-frontend/UIX-237-multi-field-listing-search-requires-every-field-to-match.md) |
| C-POL-81 | policies listing › C-POL-81 the status filter narrows the list and survives a reload | ✅ |  |
| C-POL-82 | policies listing › C-POL-82 the type filter splits system and custom policies | ✅ |  |
| C-POL-83 | policies listing › C-POL-83 a row opens the details page; Back returns to the same filtered list | ✅ |  |
| C-POL-84 | policies listing › C-POL-84 the details header shows the type, policy version and document version | ✅ |  |
| C-POL-85 | policies listing › C-POL-85 the Statements tab: summaries, deny overrides, wildcard counts; expand and collapse show the pattern annotations | ✅ |  |
| C-POL-86 | policies listing › C-POL-86 the Services tab lists the services the policy is applied to; a service opens; none shows the empty state | ✅ |  |
| C-POL-87 | policies listing › C-POL-87 the Roles tab lists the roles the policy is attached to; a role opens on its Policies tab; none shows the empty state | ✅ |  |
| C-POL-88 | policies listing › C-POL-88 the selected tab is in the URL: a reload keeps it | ✅ |  |
| C-POL-89 | policies listing › C-POL-89 axe scan and raw-key check: the listing, the row menu and every details tab | ✅ |  |
| C-POL-90 | policies listing › C-POL-90 keyboard only: Tab reaches New Policy, Enter opens /policies/create; tabs switch with the arrow keys | ✅ |  |
| C-POL-91 | policies listing › C-POL-91 axe scan: the Services tab rows hold no interactive control inside another | ❌ | [UIX-234](../../../planning/backlog/README.md) |
| C-POL-100 | permission denied for a lesser role › C-POL-100 a policy:read-only admin sees the list and details but not New Policy; create and edit are refused | ✅ |  |
| C-POL-101 | permission denied for a lesser role › C-POL-101 a policy:read-only admin is not offered Edit, status change or Delete in the row menu and the details header | ❌ | [UIX-233](../../../planning/backlog/README.md) |
| C-POL-102 | permission denied for a lesser role › C-POL-102 the same admin's browser sends create, update, status and delete: every write is 403 and nothing changes | ✅ |  |
| C-POL-103 | permission denied for a lesser role › C-POL-103 an admin with no policy permission is refused every read route; the console route says so | ✅ |  |
| C-POL-104 | permission denied for a lesser role › C-POL-104 an admin who may write but has no step-up is refused update, status and delete (policy changes need a fresh MFA) | ✅ |  |
| C-POL-105 | permission denied for a lesser role › C-POL-105 an admin cannot widen an applied policy beyond what they hold: the update is refused and the document is unchanged | ✅ |  |
| C-POL-106 | permission denied for a lesser role › C-POL-106 axe scan: the access-denied page | ✅ |  |
| C-POL-110 | cross-tenant isolation › C-POL-110 another tenant's policy is not found in this console: details, edit, listing search | ✅ |  |
| C-POL-111 | cross-tenant isolation › C-POL-111 the tenant API answers 404 for another tenant's policy: reads, writes and the sub-routes | ✅ |  |
| C-POL-112 | cross-tenant isolation › C-POL-112 another tenant's policy cannot be applied to this tenant's service | ✅ |  |
| C-POL-113 | cross-tenant isolation › C-POL-113 creating a policy with the name another tenant uses succeeds: uniqueness is per tenant | ✅ |  |
| C-POL-114 | cross-tenant isolation › C-POL-114 a policy created here is absent from another tenant's listing | ✅ |  |

## console/services

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| — | services listing and details › C-SVC-80b search by name, display name, description and version; a miss shows the empty state | ✅ |  |
| — | create service › C-SVC-06b multi-byte text at the character limit is saved (a 255-character description of é) | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| — | create service › C-SVC-09b uniqueness is per tenant: the same name is free in another tenant | ✅ |  |
| — | assign policies to a service › C-SVC-69b axe scan: the Policies tab with an assigned policy (a row is a button that holds a menu button) | ❌ | [UIX-234](../../../planning/backlog/README.md) |
| C-SVC-01 | create service › C-SVC-01 happy path: every field, saved as entered | ✅ |  |
| C-SVC-02 | create service › C-SVC-02 required fields empty: inline errors, summary, no request | ✅ |  |
| C-SVC-03 | create service › C-SVC-03 invalid characters in the name are stripped as typed, so no pattern error can be reached; the server is the only gate | ✅ |  |
| C-SVC-04 | create service › C-SVC-04 a service name typed with capitals keeps every letter | ❌ | [UIX-223](../../../planning/backlog/README.md) |
| C-SVC-05 | create service › C-SVC-05 boundaries: name 2/3/50/51 and whitespace-only, display 2/3/100/101, version 20/21, description 255/256 | ✅ |  |
| C-SVC-06 | create service › C-SVC-06 boundaries saved by the server: 3 and 50 character names, 20 character version, 255 description | ✅ |  |
| C-SVC-07 | create service › C-SVC-07 the server refuses what the console refuses: a name with spaces or capitals, a blank version | ❌ | [IAM-041](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-041-service-name-rules-not-enforced-by-server.md) |
| C-SVC-08 | create service › C-SVC-08 duplicate name: 409 shown on the field, one service remains | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-SVC-09 | create service › C-SVC-09 a name differing only by case is a duplicate | ❌ | [IAM-041](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-041-service-name-rules-not-enforced-by-server.md) |
| C-SVC-10 | create service › C-SVC-10 double click Create Service: exactly one POST, one service | ✅ |  |
| C-SVC-11 | create service › C-SVC-11 POST answers 500: error shown, values kept, form re-enabled, no raw keys | ✅ |  |
| C-SVC-12 | create service › C-SVC-12 a real 4xx from the server (409) keeps the values and re-enables the form | ✅ |  |
| C-SVC-13 | create service › C-SVC-13 reload on a dirty form prompts; the form is empty afterwards and nothing is created | ✅ |  |
| C-SVC-14 | create service › C-SVC-14 Cancel with edits asks first (Keep editing, then Discard); Back after a create sends no write | ✅ |  |
| C-SVC-15 | create service › C-SVC-15 keyboard only: Tab through the fields in order, Enter submits | ✅ |  |
| C-SVC-16 | create service › C-SVC-16 axe and raw-key scan: the empty form, every error shown, the discard dialog | ✅ |  |
| C-SVC-20 | edit service › C-SVC-20 happy path: change display name, description, version and status; saved | ✅ |  |
| C-SVC-21 | edit service › C-SVC-21 empty required fields: errors, summary, no PUT | ✅ |  |
| C-SVC-22 | edit service › C-SVC-22 51-character name and 21-character version: errors, no PUT | ✅ |  |
| C-SVC-23 | edit service › C-SVC-23 renaming onto another service's name: 409 on the field, the service is unchanged | ❌ | [UIX-224](../../../planning/backlog/README.md) |
| C-SVC-24 | edit service › C-SVC-24 double click Update Service: exactly one PUT | ✅ |  |
| C-SVC-25 | edit service › C-SVC-25 PUT answers 500: error toast, the edit stays in the form, service unchanged | ✅ |  |
| C-SVC-26 | edit service › C-SVC-26 an unknown or malformed id shows "Service not found"; no raw keys | ✅ |  |
| C-SVC-27 | edit service › C-SVC-27 Back with an unsaved edit asks first; saving then reloading shows the saved value | ✅ |  |
| C-SVC-28 | edit service › C-SVC-28 keyboard only: Tab to Display Name, replace, Enter | ✅ |  |
| C-SVC-29 | edit service › C-SVC-29 axe and raw-key scan: the edit form | ✅ |  |
| C-SVC-30 | service status › C-SVC-30 every transition from the list row: confirm, toast, badge, saved | ✅ |  |
| C-SVC-31 | service status › C-SVC-31 the row and header menus offer every status except the current one, and never Activate on an active service | ✅ |  |
| C-SVC-32 | service status › C-SVC-32 from the details page: Deactivate, then Activate; the badge follows | ✅ |  |
| C-SVC-33 | service status › C-SVC-33 the confirm dialogs explain the effect (Deactivate is destructive, Activate restorative) | ✅ |  |
| C-SVC-34 | service status › C-SVC-34 double click on the confirm button: exactly one PUT | ✅ |  |
| C-SVC-35 | service status › C-SVC-35 Cancel and Escape send nothing and leave the status | ✅ |  |
| C-SVC-36 | service status › C-SVC-36 PUT answers 500: error toast, no success toast, the badge is unchanged | ✅ |  |
| C-SVC-37 | service status › C-SVC-37 keyboard only: open the row menu, pick Deprecate, confirm with Enter | ✅ |  |
| C-SVC-38 | service status › C-SVC-38 axe and raw-key scan: the status confirm dialog and the toast | ✅ |  |
| C-SVC-39 | service status › C-SVC-39 a system service offers no status change, edit or delete; the API refuses them | ✅ |  |
| C-SVC-40 | service status › C-SVC-40 the status transition is refused by the server for an unknown value; nothing changes | ✅ |  |
| C-SVC-50 | delete service › C-SVC-50 from the details page: type-to-confirm, toast, back on the list, gone | ✅ |  |
| C-SVC-51 | delete service › C-SVC-51 from the list row; the service disappears from the listing | ✅ |  |
| C-SVC-52 | delete service › C-SVC-52 double click on Delete: exactly one DELETE | ✅ |  |
| C-SVC-53 | delete service › C-SVC-53 typing the name then Cancel sends nothing; the service stays | ✅ |  |
| C-SVC-54 | delete service › C-SVC-54 DELETE answers 500: error toast, still on the details page, service kept | ✅ |  |
| C-SVC-55 | delete service › C-SVC-55 deleting a service that has a policy assigned removes the service; the policy survives | ✅ |  |
| C-SVC-56 | delete service › C-SVC-56 keyboard only: type the name, Tab to Delete, Enter | ✅ |  |
| C-SVC-57 | delete service › C-SVC-57 axe and raw-key scan: the delete dialog | ✅ |  |
| C-SVC-60 | assign policies to a service › C-SVC-60 happy path: search, tick, Assign Policies; listed on the tab and held by the API | ✅ |  |
| C-SVC-61 | assign policies to a service › C-SVC-61 nothing ticked: Assign is disabled; an already assigned policy is not offered; no match shows the empty copy | ✅ |  |
| C-SVC-62 | assign policies to a service › C-SVC-62 Select all ticks every listed policy; Assign Policies assigns them all; unticking all clears | ✅ |  |
| C-SVC-63 | assign policies to a service › C-SVC-63 assigning a policy the service already holds is idempotent at the API (no duplicate) | ✅ |  |
| C-SVC-64 | assign policies to a service › C-SVC-64 double click Assign Policies: exactly one POST per policy | ❌ | [UIX-226](../../../planning/backlog/README.md) |
| C-SVC-65 | assign policies to a service › C-SVC-65 POST answers 500: error toast, the dialog stays with the selection | ✅ |  |
| C-SVC-66 | assign policies to a service › C-SVC-66 a real 4xx: the policy was deleted while the dialog was open; the refusal is shown, nothing assigned | ✅ |  |
| C-SVC-67 | assign policies to a service › C-SVC-67 Cancel after ticking sends nothing; reload keeps the Policies tab | ✅ |  |
| C-SVC-68 | assign policies to a service › C-SVC-68 keyboard only: open the dialog, type the search, Space on the checkbox, Enter on Assign | ✅ |  |
| C-SVC-69 | assign policies to a service › C-SVC-69 axe and raw-key scan: the empty Policies tab and the assign dialog | ✅ |  |
| C-SVC-70 | remove a policy from a service › C-SVC-70 Remove from Service → Remove: toast, gone from the tab, API drops it, the policy itself survives | ✅ |  |
| C-SVC-71 | remove a policy from a service › C-SVC-71 double click Remove: exactly one DELETE | ✅ |  |
| C-SVC-72 | remove a policy from a service › C-SVC-72 Cancel and Escape send nothing; the policy stays assigned | ✅ |  |
| C-SVC-73 | remove a policy from a service › C-SVC-73 DELETE answers 500: error toast, no success claimed, the policy is still listed | ✅ |  |
| C-SVC-75 | remove a policy from a service › C-SVC-75 keyboard only: open the row menu, Remove from Service, confirm with Enter | ✅ |  |
| C-SVC-76 | remove a policy from a service › C-SVC-76 axe and raw-key scan: the row menu and the remove dialog | ✅ |  |
| C-SVC-80 | services listing and details › C-SVC-80 search finds a service by its name | ❌ | [UIX-237](../../../planning/backlog/14-frontend/UIX-237-multi-field-listing-search-requires-every-field-to-match.md) |
| C-SVC-81 | services listing and details › C-SVC-81 the status filter narrows the list and survives a reload; the Type filter separates system services | ✅ |  |
| C-SVC-82 | services listing and details › C-SVC-82 a row opens the details page; Back returns to the same filtered list | ✅ |  |
| C-SVC-83 | services listing and details › C-SVC-83 the header shows name, version, type and status as catalog copy; system services are marked | ✅ |  |
| C-SVC-84 | services listing and details › C-SVC-84 the APIs tab lists the service's APIs and shows an empty state without any | ✅ |  |
| C-SVC-85 | services listing and details › C-SVC-85 axe and raw-key scan: the listing, the row menu, the details header and both tabs | ✅ |  |
| C-SVC-86 | services listing and details › C-SVC-86 keyboard only: Tab reaches search, then New Service; Enter opens /services/create | ✅ |  |
| C-SVC-87 | services listing and details › C-SVC-87 the details tab is part of the URL: it survives a reload and Back | ✅ |  |
| C-SVC-90 | permission denied for a lesser role › C-SVC-90 a service:read-only admin sees the list but not New Service; create and edit are refused | ✅ |  |
| C-SVC-91 | permission denied for a lesser role › C-SVC-91 a service:read-only admin is not offered Edit, status changes, Delete, Add Policy or Remove from Service | ❌ | [UIX-233](../../../planning/backlog/README.md) |
| C-SVC-92 | permission denied for a lesser role › C-SVC-92 writes from a service:read-only session are refused by the server (403), nothing changes | ✅ |  |
| C-SVC-93 | permission denied for a lesser role › C-SVC-93 a service:policy:assign holder cannot remove, and a role holding neither is refused both ways | ✅ |  |
| C-SVC-95 | cross-tenant isolation › C-SVC-95 another tenant's service is not found in this console: details, edit, listing search | ✅ |  |
| C-SVC-96 | cross-tenant isolation › C-SVC-96 the API answers 404 for another tenant's service, for reads and writes alike | ✅ |  |
| C-SVC-97 | cross-tenant isolation › C-SVC-97 another tenant's policy cannot be assigned to this tenant's service, and is not offered in the dialog | ✅ |  |

The Playwright HTML report for this run is [`html/index.html`](html/index.html) (open it with `npx playwright show-report <dir>/html`).
