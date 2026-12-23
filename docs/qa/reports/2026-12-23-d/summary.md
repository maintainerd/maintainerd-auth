# QA report

Generated 2026-12-23T06:57:57.435Z by `npm run qa:report` (web/e2e). Run status: **passed**.

Outcomes: ✅ pass, ❌ known bug (fails on a filed ticket, `knownBug()`), 💥 unexpected failure, ⚠️ flaky (passed on retry), ❓ a known-bug case that now passes (update the ticket), ⏭️ skipped.

| Area | Cases | ✅ Pass | ❌ Known bug | 💥 Fail | ⚠️ Flaky | ❓ Fixed? | ⏭️ Skipped |
|---|---|---|---|---|---|---|---|
| console/audit-logs | 27 | 21 | 6 | 0 | 0 | 0 | 0 |
| console/events | 41 | 33 | 8 | 0 | 0 | 0 | 0 |
| console/monitoring | 22 | 18 | 4 | 0 | 0 | 0 | 0 |
| console/workload-identity | 54 | 47 | 7 | 0 | 0 | 0 | 0 |
| **Total** | 144 | 119 | 25 | 0 | 0 | 0 | 0 |

## Tickets filed from these cases

- [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) — the server's "100 characters" limit counts bytes: 51 accented letters or 50 emoji are refused although the form allows 100 characters
- [IAM-042](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-042-client-apis-list-omits-the-api-identifier-so-the-federation-form-cannot-save.md) — GET /clients/{id}/apis returns every API with an empty identifier, so the federation form offers no audience and refuses any it is given
- [IAM-043](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-043-deleting-a-client-leaves-its-workload-identity-federations.md) — deleting a client soft-deletes it, so the FK cascade never fires and its workload identity federations stay listed and active
- [IAM-044](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-044-federation-create-grants-scopes-the-admin-and-the-client-do-not-hold.md) — a federation can be created for any scope of the client: an admin holding only workload-identity-federation:create can grant scopes they do not hold
- [PLT-042](../../../planning/backlog/07-platform-infra/PLT-042-first-switch-off-of-an-event-type-is-stored-as-enabled.md) — the first switch-off of an event type is stored as enabled (the create path drops the false), so the switch snaps back on
- [PLT-043](../../../planning/backlog/07-platform-infra/PLT-043-audit-rows-of-updates-carry-no-before-value.md) — audit rows of updates and status changes carry only the new value (no before), and their payload shapes differ per action
- [PLT-044](../../../planning/backlog/07-platform-infra/PLT-044-auth-events-list-ignores-an-unparseable-date-filter.md) — GET /auth-events answers 200 with the unfiltered list when date_from or date_to cannot be parsed
- [PLT-045](../../../planning/backlog/07-platform-infra/PLT-045-event-route-update-without-enabled-turns-the-route-on.md) — PUT /event-routes/{id} with no "enabled" answers 200 and turns the route on: an empty or mistyped body silently re-enables a disabled route
- [UIX-253](../../../planning/backlog/14-frontend/UIX-253-event-route-duplicate-409-is-a-toast-only.md) — the event route form shows a 409 duplicate only as a generic toast, not on the Event type field (the UIX-224 class)
- [UIX-254](../../../planning/backlog/14-frontend/UIX-254-event-type-switches-offered-without-webhook-endpoint-update.md) — the Event Types tab offers every on/off switch to an admin without webhook-endpoint:update, and shows state it cannot read
- [UIX-255](../../../planning/backlog/14-frontend/UIX-255-open-select-list-fails-axe-scrollable-region.md) — the scrollable viewport of an open select list is not keyboard-focusable (axe scrollable-region-focusable)
- [UIX-256](../../../planning/backlog/14-frontend/UIX-256-audit-resource-filter-offers-eight-of-the-resource-types.md) — the audit Resource filter lists 8 resource types; the log holds more (event_route, route, profile, workload_identity_federation, …) that cannot be filtered
- [UIX-257](../../../planning/backlog/14-frontend/UIX-257-audit-and-sign-in-log-search-require-every-field-to-match.md) — the sign-in log search sends the term as both event_type and ip_address, and the server ANDs them: a type or an address alone finds nothing
- [UIX-258](../../../planning/backlog/14-frontend/UIX-258-monitoring-offers-both-tabs-to-anyone-who-may-read-either.md) — Monitoring offers both tabs to anyone who may read either, and opens the Sign-in Logs tab by default even for an admin who may read only the audit log
- [UIX-259](../../../planning/backlog/14-frontend/UIX-259-clearing-listing-filters-leaves-them-in-the-url.md) — clearing the filters of a listing leaves them in the URL, so a reload or a shared link applies them again
- [UIX-260](../../../planning/backlog/14-frontend/UIX-260-sign-in-log-sort-controls-do-nothing.md) — the sign-in log shows a sort arrow and sends sort_by/sort_order, but the server ignores them: "ascending" still lists newest first
- [UIX-261](../../../planning/backlog/14-frontend/UIX-261-sign-in-log-export-opens-the-spa-not-the-api.md) — the Export menu opens /auth-events/export on the console origin (no /api/v1 base), which is the SPA's not-found page, not the file
- [UIX-262](../../../planning/backlog/14-frontend/UIX-262-url-inputs-show-the-browsers-tooltip-instead-of-the-forms-message.md) — URL inputs are type=url inside a form without noValidate: the browser's tooltip replaces the form's translated message and aria-invalid
- [UIX-263](../../../planning/backlog/14-frontend/UIX-263-workload-identity-menus-offered-to-a-read-only-admin.md) — the workload identity row menu and details header offer Edit, Activate/Deactivate and Delete to an admin who may only read
- [UIX-264](../../../planning/backlog/14-frontend/UIX-264-workload-identity-form-keeps-submitted-values-after-back.md) — the workload identity form keeps the submitted values when the browser goes Back to it (the UIX-239 class)
- [UIX-265](../../../planning/backlog/14-frontend/UIX-265-disabled-event-type-row-fails-contrast.md) — the row of a disabled event type is dimmed with opacity-50, which drops its key and description below the 4.5:1 contrast of WCAG 1.4.3

## console/audit-logs

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-AUD-01 | audit log list › C-AUD-01 the list shows action, outcome, actor, resource id, address and time, newest first; a row opens its details and Back returns | ✅ |  |
| C-AUD-02 | audit log list › C-AUD-02 the details page shows what the API holds: action, actor, resource, outcome, address, time and the changes | ✅ |  |
| C-AUD-03 | audit log list › C-AUD-03 the Resource and Outcome filters narrow the list; they are in the URL, survive a reload and clear | ✅ |  |
| C-AUD-04 | audit log list › C-AUD-04 the filters send the server what the log holds: every outcome and resource type of the API list matches | ✅ |  |
| C-AUD-05 | audit log list › C-AUD-05 the search box finds entries by their action or resource type | ❌ | [UIX-257](../../../planning/backlog/14-frontend/UIX-257-audit-and-sign-in-log-search-require-every-field-to-match.md) |
| C-AUD-06 | audit log list › C-AUD-06 paging: 10 rows a page, next, previous, first, last and the page size; the counts match the API | ✅ |  |
| C-AUD-07 | audit log list › C-AUD-07 the API pages, clamps and omits the total on request: limit above 100 is cut to 100, a page past the end is empty, include_total=false drops the count | ✅ |  |
| C-AUD-08 | audit log list › C-AUD-08 sorting: a column header sorts the list, ascending then descending, in the URL and in the API | ✅ |  |
| C-AUD-09 | audit log list › C-AUD-09 the Resource filter offers every resource type the log holds | ❌ | [UIX-256](../../../planning/backlog/14-frontend/UIX-256-audit-resource-filter-offers-eight-of-the-resource-types.md) |
| C-AUD-10 | audit log list › C-AUD-10 the log has no date filter: date_from and date_to are not honoured by the API, and the list offers none | ✅ |  |
| C-AUD-11 | audit log details states › C-AUD-11 a failure entry shows its outcome badge and its status; an unknown id and a malformed id say "Audit entry not found" | ✅ |  |
| C-AUD-12 | audit log details states › C-AUD-12 the log is read-only: no route changes or removes an entry, for a super-admin either | ✅ |  |
| C-AUD-13 | the audit trail of administrator actions › C-AUD-13 user writes made in the console: one row each, with the acting admin, the address and the outcome | ✅ |  |
| C-AUD-14 | the audit trail of administrator actions › C-AUD-14 role, event route and event type writes, including one made through the form, carry the acting admin | ✅ |  |
| C-AUD-15 | the audit trail of administrator actions › C-AUD-15 an update row holds the value before and after the change | ❌ | [PLT-043](../../../planning/backlog/07-platform-infra/PLT-043-audit-rows-of-updates-carry-no-before-value.md) |
| C-AUD-16 | the audit trail of administrator actions › C-AUD-16 a refused write is recorded as a failure with the admin who sent it | ✅ |  |
| C-AUD-17 | the audit trail of administrator actions › C-AUD-17 two admins acting at once are told apart: each row names its own actor | ✅ |  |
| C-AUD-20 | server errors › C-AUD-20 the list and an entry answered with 500: an error is shown, not a blank page and not "no entries" | ✅ |  |
| C-AUD-21 | permission denied for a lesser role › C-AUD-21 an audit:read admin reads the list and every entry, and nothing in the log offers a change | ✅ |  |
| C-AUD-22 | permission denied for a lesser role › C-AUD-22 an auth_event:read-only admin is not offered the Audit Log tab, and the audit routes and API refuse them | ❌ | [UIX-258](../../../planning/backlog/14-frontend/UIX-258-monitoring-offers-both-tabs-to-anyone-who-may-read-either.md) |
| C-AUD-23 | permission denied for a lesser role › C-AUD-23 an audit:read-only admin opening Monitoring lands on a tab they can use | ❌ | [UIX-258](../../../planning/backlog/14-frontend/UIX-258-monitoring-offers-both-tabs-to-anyone-who-may-read-either.md) |
| C-AUD-24 | permission denied for a lesser role › C-AUD-24 an admin with no audit permission gets "You don't have access" on Monitoring and the entry route, and 403 from the API | ✅ |  |
| C-AUD-25 | isolation › C-AUD-25 an entry id that is not this tenant's answers 404; a write on another tenant is attributed to the root admin who made it | ✅ |  |
| C-AUD-26 | leaving the page › C-AUD-26 Back from an entry returns to the same filtered, paged list; a reload of the entry stays on it | ✅ |  |
| C-AUD-27 | audit log axe and translation keys › C-AUD-27 axe and raw keys: the list, the open filters, the empty search and the details page | ✅ |  |
| C-AUD-28 | audit log axe and translation keys › C-AUD-28 keyboard only: Tab to the search and Filters, tick a filter with Space, Escape returns to Filters, Tab into a row and Enter opens the entry | ✅ |  |
| C-AUD-29 | audit log list › C-AUD-29 Clear search & filters also clears them from the URL: a reload shows the unfiltered list | ❌ | [UIX-259](../../../planning/backlog/14-frontend/UIX-259-clearing-listing-filters-leaves-them-in-the-url.md) |

## console/events

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-EVT-01 | event routes › C-EVT-01 create a route from the form: toast, back on the list, the API holds an enabled RabbitMQ route | ✅ |  |
| C-EVT-02 | event routes › C-EVT-02 edit a route: the type is read-only, the Enabled switch saves; from the row menu and by clicking the row | ✅ |  |
| C-EVT-03 | event routes › C-EVT-03 disable asks first and says what stops; enable asks nothing; both are saved and toasted | ✅ |  |
| C-EVT-04 | event routes › C-EVT-04 delete types the key to confirm; toast, gone from the list and the API, and the type can be routed again | ✅ |  |
| C-EVT-05 | event routes › C-EVT-05 the create form offers only event types without a route; the list searches by key and filters by status; both survive a reload | ✅ |  |
| C-EVT-06 | event routes › C-EVT-06 the tab is in the URL: Event Routes and Event Types survive a reload; Webhooks is the first tab | ✅ |  |
| C-EVT-07 | event routes › C-EVT-07 empty form: the event type is required, on the field, aria-invalid, and no POST | ✅ |  |
| C-EVT-08 | event routes › C-EVT-08 the server refuses a non-UUID, an unknown and a missing event type, and a bad route id | ✅ |  |
| C-EVT-09 | event route duplicates › C-EVT-09 a second route for an event type is refused with 409, and the form shows it on the Event type field | ❌ | [UIX-253](../../../planning/backlog/14-frontend/UIX-253-event-route-duplicate-409-is-a-toast-only.md) |
| C-EVT-10 | event route double submit › C-EVT-10 double click Create Route and Update Route: one POST, one PUT | ✅ |  |
| C-EVT-11 | event route double submit › C-EVT-11 double click the Disable confirm and the Delete confirm: one PUT, one DELETE | ✅ |  |
| C-EVT-12 | event route server errors › C-EVT-12 create answered with 500: the error is shown, the choice is kept, the button works again, nothing is created | ✅ |  |
| C-EVT-13 | event route server errors › C-EVT-13 update, disable, enable and delete answered with 500: shown, nothing claims success, the route is as it was | ✅ |  |
| C-EVT-14 | event route server errors › C-EVT-14 a real 404: the route was deleted elsewhere, the console says so and claims no success | ✅ |  |
| C-EVT-15 | event route server errors › C-EVT-15 the list and the catalog fail to load (500): an error state, not a blank page; an unknown route id says so | ✅ |  |
| C-EVT-16 | leaving an event route form half-way › C-EVT-16 Cancel on a dirty create form asks first: Keep editing keeps the choice, Discard leaves with no POST | ✅ |  |
| C-EVT-17 | leaving an event route form half-way › C-EVT-17 reload mid-form asks first and then shows an empty form; the browser Back after a create sends nothing | ✅ |  |
| C-EVT-18 | leaving an event route form half-way › C-EVT-18 an edit left half-way prompts; after Update and a reload the form shows the saved value | ✅ |  |
| C-EVT-19 | event routes › C-EVT-19 an update that does not say whether to enable or disable is refused, not read as "enable" | ❌ | [PLT-045](../../../planning/backlog/07-platform-infra/PLT-045-event-route-update-without-enabled-turns-the-route-on.md) |
| C-EVT-20 | permission denied for a lesser role › C-EVT-20 an event-route:read admin sees Event Routes and Event Types, not Webhooks, New Route, a row menu or the form routes | ✅ |  |
| C-EVT-21 | permission denied for a lesser role › C-EVT-21 the same admin is not offered the event type switches, which need webhook-endpoint:update | ❌ | [UIX-254](../../../planning/backlog/14-frontend/UIX-254-event-type-switches-offered-without-webhook-endpoint-update.md) |
| C-EVT-22 | permission denied for a lesser role › C-EVT-22 the same admin's browser sends create, update, delete and the event type toggle: every write is 403 and nothing changes | ✅ |  |
| C-EVT-23 | permission denied for a lesser role › C-EVT-23 a webhook-endpoint:read admin sees Webhooks and Event Types, and the routes tab and API are closed to them | ✅ |  |
| C-EVT-24 | permission denied for a lesser role › C-EVT-24 an admin with no event permission gets "You don't have access" on /events and 403 on every event API | ✅ |  |
| C-EVT-25 | permission denied for a lesser role › C-EVT-25 an admin who may write but has no step-up (password only) is refused create, update, delete and the toggle | ✅ |  |
| C-EVT-26 | isolation › C-EVT-26 ids that are not this tenant's (another tenant's, unknown) answer 404 on read, update and delete, and create refuses them | ✅ |  |
| C-EVT-30 | event types › C-EVT-30 the switch turns a type off for the tenant and on again: toast, the API override, the dimmed row | ❌ | [PLT-042](../../../planning/backlog/07-platform-infra/PLT-042-first-switch-off-of-an-event-type-is-stored-as-enabled.md) |
| C-EVT-31 | event types › C-EVT-31 the catalog is grouped by category with counts; search matches key, category and description; a miss says so | ✅ |  |
| C-EVT-32 | event types › C-EVT-32 the toggle API refuses a missing or malformed event type id, and an unknown one is a 404 | ✅ |  |
| C-EVT-33 | event types › C-EVT-33 the toggle answered with 500: shown, the switch stays where the server has it, nothing is saved | ✅ |  |
| C-EVT-34 | event types › C-EVT-34 the Event Types tab of an event-route:read admin shows a type the tenant switched off as off | ❌ | [UIX-254](../../../planning/backlog/14-frontend/UIX-254-event-type-switches-offered-without-webhook-endpoint-update.md) |
| C-EVT-35 | event types › C-EVT-35 keyboard: Tab to a switch, Space flips it; the focus stays on it. axe and raw keys on the tab | ✅ |  |
| C-EVT-36 | event types › C-EVT-36 the catalog API is the same for the browser as for the operator and lists every category | ✅ |  |
| C-EVT-37 | event types › C-EVT-37 the API stores the first switch-off of an event type as disabled, and answers what it stored | ❌ | [PLT-042](../../../planning/backlog/07-platform-infra/PLT-042-first-switch-off-of-an-event-type-is-stored-as-enabled.md) |
| C-EVT-38 | event types › C-EVT-38 a switched-off event type is still readable: the dimmed row meets the contrast threshold | ❌ | [UIX-265](../../../planning/backlog/14-frontend/UIX-265-disabled-event-type-row-fails-contrast.md) |
| C-EVT-40 | event routes keyboard, axe and translation keys › C-EVT-40 keyboard only: New Route, pick the type with the arrow keys, Tab to Create Route, Enter | ✅ |  |
| C-EVT-41 | event routes keyboard, axe and translation keys › C-EVT-41 keyboard only: row menu → Edit Route, Space on the switch, Tab to Update Route, Enter | ✅ |  |
| C-EVT-42 | event routes keyboard, axe and translation keys › C-EVT-42 keyboard only: Disable confirmed with Enter, then Delete with the key typed and Enter; focus returns to the page after each dialog | ✅ |  |
| C-EVT-43 | event routes keyboard, axe and translation keys › C-EVT-43 axe and raw keys: the list, the empty and the filtered list, both forms with errors, every dialog and the toast | ✅ |  |
| C-EVT-44 | event routes keyboard, axe and translation keys › C-EVT-44 axe and raw keys: the tab bar and the event types tab | ✅ |  |
| C-EVT-45 | event routes keyboard, axe and translation keys › C-EVT-45 axe: the open event type list of the create form | ❌ | [UIX-255](../../../planning/backlog/14-frontend/UIX-255-open-select-list-fails-axe-scrollable-region.md) |

## console/monitoring

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-MON-01 | sign-in log › C-MON-01 the list shows event, category, severity, result, address and time; a row opens its details and Back returns | ✅ |  |
| C-MON-02 | sign-in log › C-MON-02 the details page shows what the API holds: ids, category, severity, result, address, agent, description and time | ✅ |  |
| C-MON-03 | sign-in log › C-MON-03 the Category, Severity and Result filters narrow the list and the API; invalid values are refused; they survive a reload | ✅ |  |
| C-MON-04 | sign-in log › C-MON-04 date ranges: date_from and date_to bound the list inclusively, a window that holds nothing is empty, an inverted one too | ✅ |  |
| C-MON-05 | sign-in log › C-MON-05 an unparseable date is refused, not silently ignored | ❌ | [PLT-044](../../../planning/backlog/07-platform-infra/PLT-044-auth-events-list-ignores-an-unparseable-date-filter.md) |
| C-MON-06 | sign-in log › C-MON-06 paging: limit and page, a page past the end, the clamp at 100, the total on request and off; the total is exact below the cap | ✅ |  |
| C-MON-07 | sign-in log › C-MON-07 the pager shows the API total and moves between pages with the page in the URL | ✅ |  |
| C-MON-08 | sign-in log › C-MON-08 the search box finds events by type prefix or by address | ❌ | [UIX-257](../../../planning/backlog/14-frontend/UIX-257-audit-and-sign-in-log-search-require-every-field-to-match.md) |
| C-MON-09 | sign-in log › C-MON-09 the Timestamp header sorts the list; the order on screen is the order of the API | ❌ | [UIX-260](../../../planning/backlog/14-frontend/UIX-260-sign-in-log-sort-controls-do-nothing.md) |
| C-MON-10 | sign-in log details states › C-MON-10 an unknown or malformed event id says "Event not found"; an event of this tenant opens by its id after a reload | ✅ |  |
| C-MON-11 | sign-in log details states › C-MON-11 the list is read-only: no route changes or removes an event | ✅ |  |
| C-MON-12 | export and count › C-MON-12 the API exports the filtered events as CSV and JSON, and the export itself is an event | ✅ |  |
| C-MON-13 | export and count › C-MON-13 the Export menu opens the export with the filters, from the API | ❌ | [UIX-261](../../../planning/backlog/14-frontend/UIX-261-sign-in-log-export-opens-the-spa-not-the-api.md) |
| C-MON-14 | export and count › C-MON-14 the count endpoint needs an event type and counts the tenant's events of it | ✅ |  |
| C-MON-20 | server errors › C-MON-20 the list and an event answered with 500: an error is shown, not a blank page and not "no events" | ✅ |  |
| C-MON-21 | permission denied for a lesser role › C-MON-21 an auth_event:read admin reads the list, an event, the export and the count; nothing offers a change | ✅ |  |
| C-MON-22 | permission denied for a lesser role › C-MON-22 an audit:read-only admin is refused every auth event route, and the refused export leaves no export event | ✅ |  |
| C-MON-23 | permission denied for a lesser role › C-MON-23 an admin with no monitoring permission gets "You don't have access" and 403 from the API | ✅ |  |
| C-MON-24 | isolation › C-MON-24 sign-ins in another tenant are not in this tenant's log, its list, its export or its count; the same sign-in here is | ✅ |  |
| C-MON-25 | leaving the page › C-MON-25 Back from an event returns to the same filtered, paged list; a reload of the event or of the tab stays put | ✅ |  |
| C-MON-30 | sign-in log axe and translation keys › C-MON-30 axe and raw keys: the list, the open filters, the export menu, the empty search and the details page | ✅ |  |
| C-MON-31 | sign-in log axe and translation keys › C-MON-31 keyboard only: Tab to the search, Filters, Columns and Export; Escape returns to Export; Tab into a row and Enter opens the event | ✅ |  |

## console/workload-identity

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-WLI-01 | create a federation › C-WLI-01 create with every field: toast, back on the list, the API returns exactly what was entered, the audit log records it | ✅ |  |
| C-WLI-02 | create a federation › C-WLI-02 create inactive and with the defaults: Active off is saved, the subject claim defaults to sub, scopes and mapping stay empty | ✅ |  |
| C-WLI-03 | create a federation › C-WLI-03 empty form: Name, Client, Issuer URL, Audience and Subject pattern are required, each on its field, aria-invalid, and no POST | ✅ |  |
| C-WLI-04 | create a federation › C-WLI-04 whitespace-only Name, Audience and Subject pattern count as empty | ✅ |  |
| C-WLI-05 | create a federation › C-WLI-05 issuer URL rules: http and a trailing slash are refused on the field with their own message; a non-URL is stopped; no POST | ✅ |  |
| C-WLI-06 | create a federation › C-WLI-06 subject pattern rules: a wildcard first, or too few literal characters before it, is refused; an exact value and an anchored wildcard pass | ✅ |  |
| C-WLI-07 | create a federation › C-WLI-07 attribute mapping rules: reserved and malformed target claims, an empty source or target, and more than 16 entries are refused on the editor | ✅ |  |
| C-WLI-08 | create a federation › C-WLI-08 boundary lengths on the form: Name 100/101, Description 2000/2001, Audience 512/513, Subject claim 100/101, Subject pattern 512/513, a scope of 128/129 | ✅ |  |
| C-WLI-09 | create a federation › C-WLI-09 the server limits agree with the form: Name, Description, Audience, Subject claim, Subject pattern, a scope, an issuer one over the limit are 400; the limit itself passes the length rule | ✅ |  |
| C-WLI-10 | create a federation › C-WLI-10 padded and multi-byte values: a name with spaces around it is saved trimmed; 50 accented characters (100 bytes) save through the form | ✅ |  |
| C-WLI-11 | create a federation › C-WLI-11 a federation name is unique in the tenant, case included: the form shows the 409 on Name, nothing is created twice | ✅ |  |
| C-WLI-12 | create a federation › C-WLI-12 double click Create Federation: one POST, one federation | ✅ |  |
| C-WLI-13 | create a federation › C-WLI-13 create answered with 500: the error is shown, the values are kept, the button works again, nothing is created | ✅ |  |
| C-WLI-14 | create a federation › C-WLI-14 real refusals: an issuer that is not an OIDC issuer is shown on Issuer URL; an audience that is not a linked API on Audience; nothing is created | ✅ |  |
| C-WLI-15 | create a federation › C-WLI-15 a client with no linked API says so, offers no quick-fill and cannot be saved | ✅ |  |
| C-WLI-16 | create a federation › C-WLI-16 an inactive API cannot be the audience: the quick-fill leaves it out and the server refuses it | ✅ |  |
| C-WLI-17 | create a federation › C-WLI-17 a value that is not a URL shows the form's own message on Issuer URL, not the browser's tooltip | ❌ | [UIX-262](../../../planning/backlog/14-frontend/UIX-262-url-inputs-show-the-browsers-tooltip-instead-of-the-forms-message.md) |
| C-WLI-18 | create a federation without the test patch › C-WLI-18 a client with a linked, active API is offered that API as the audience, and the form saves with it | ❌ | [IAM-042](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-042-client-apis-list-omits-the-api-identifier-so-the-federation-form-cannot-save.md) |
| C-WLI-19 | create a federation › C-WLI-19 a name of 100 characters is accepted whatever the characters: 100 accented letters and 100 emoji save, as 100 ASCII letters do | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-WLI-20 | allowed scopes picker › C-WLI-20 Browse adds a typed scope to the field; a scope over 128 characters typed in the field is refused | ✅ |  |
| C-WLI-30 | listing and details › C-WLI-30 the list shows federation, issuer host, subject pattern, scopes, status and age; search by name, the Status filter and a reload | ✅ |  |
| C-WLI-31 | listing and details › C-WLI-31 a scope-less federation says None; search is by name only, case-insensitive and by substring | ✅ |  |
| C-WLI-32 | listing and details › C-WLI-32 the details page shows the header, the Trust tab and the Issued Token tab with what the API holds | ✅ |  |
| C-WLI-33 | listing and details › C-WLI-33 an unknown or malformed id says "Federation not found" on details and on edit | ✅ |  |
| C-WLI-34 | listing and details › C-WLI-34 paging: 10 rows a page; a page past the end is empty; the total matches the API | ✅ |  |
| C-WLI-40 | edit › C-WLI-40 edit: the client is fixed; change name, description, pattern, scopes and mapping; toast; the API has it | ✅ |  |
| C-WLI-41 | edit › C-WLI-41 edit: required fields cleared, a trailing-slash issuer, a bad pattern and a reserved mapping target are refused; no PUT | ✅ |  |
| C-WLI-42 | edit › C-WLI-42 edit: another federation's name is a 409 shown on Name; the server limits are the create limits | ✅ |  |
| C-WLI-43 | edit › C-WLI-43 edit: double click Save Changes sends one PUT; a 500 keeps the values and re-enables the button | ✅ |  |
| C-WLI-44 | edit › C-WLI-44 edit: Cancel and Back on a dirty form ask first; reload asks first; after Save a reload shows the saved value | ✅ |  |
| C-WLI-45 | edit › C-WLI-45 a mapping row edited in the editor and removed is saved as removed; an unsaved row prompts | ✅ |  |
| C-WLI-50 | activate, deactivate and delete › C-WLI-50 deactivate says what stops; Activate confirms too; both are toasted and saved, every other field kept | ✅ |  |
| C-WLI-51 | activate, deactivate and delete › C-WLI-51 the details page offers Edit and the menu; Cancel and Escape on the confirm send nothing | ✅ |  |
| C-WLI-52 | activate, deactivate and delete › C-WLI-52 delete types the name to confirm; toast, gone from the list and the API | ✅ |  |
| C-WLI-53 | activate, deactivate and delete › C-WLI-53 double click on the Deactivate, Activate and Delete confirms: one PUT, one PUT, one DELETE | ✅ |  |
| C-WLI-54 | activate, deactivate and delete › C-WLI-54 status and delete answered with 500, and a delete of a federation already deleted (404): shown, nothing claims success, the row stays | ✅ |  |
| C-WLI-55 | activate, deactivate and delete › C-WLI-55 a deactivated federation can be edited and stays deactivated | ✅ |  |
| C-WLI-56 | activate, deactivate and delete › C-WLI-56 deleting the client takes its federations with it, or is refused: a trust rule never outlives its client | ❌ | [IAM-043](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-043-deleting-a-client-leaves-its-workload-identity-federations.md) |
| C-WLI-60 | permission denied for a lesser role › C-WLI-60 a workload-identity-federation:read admin sees the list and details but not New Federation; create and edit are refused | ✅ |  |
| C-WLI-61 | permission denied for a lesser role › C-WLI-61 the same admin is offered View Details only in the row menu, and no Edit, status or menu on the details header | ❌ | [UIX-263](../../../planning/backlog/14-frontend/UIX-263-workload-identity-menus-offered-to-a-read-only-admin.md) |
| C-WLI-62 | permission denied for a lesser role › C-WLI-62 the same admin's browser sends create, update, delete: every write is 403 and nothing changes; reads still work | ✅ |  |
| C-WLI-63 | permission denied for a lesser role › C-WLI-63 an admin with no federation permission gets "You don't have access" and 403 on every read | ✅ |  |
| C-WLI-64 | permission denied for a lesser role › C-WLI-64 an admin who may write but has no step-up (password only) is refused create, update and delete | ✅ |  |
| C-WLI-65 | permission denied for a lesser role › C-WLI-65 an admin who may create federations cannot mint scopes they do not hold: a federation allowing a scope outside the admin's own permissions is refused | ❌ | [IAM-044](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-044-federation-create-grants-scopes-the-admin-and-the-client-do-not-hold.md) |
| C-WLI-66 | isolation › C-WLI-66 another tenant's client and API cannot back a federation here; ids that are not this tenant's are 404 on read, update and delete | ✅ |  |
| C-WLI-67 | isolation › C-WLI-67 a federation name another tenant would use is free here: names are unique per tenant (the same name on this tenant's own client is not) | ✅ |  |
| C-WLI-68 | server errors on load and leaving the form › C-WLI-68 the list and a federation answered with 500: an error is shown, not a blank page and not "no federations" | ✅ |  |
| C-WLI-69 | server errors on load and leaving the form › C-WLI-69 a dirty create form: Cancel and Back ask first, a reload asks first and shows an empty form | ✅ |  |
| C-WLI-70 | keyboard, axe and translation keys › C-WLI-70 keyboard only: New Federation, every field in order, the client from the list, Create Federation | ✅ |  |
| C-WLI-71 | keyboard, axe and translation keys › C-WLI-71 keyboard only: the row menu to Deactivate, confirm with Enter; focus returns to the opener | ✅ |  |
| C-WLI-72 | keyboard, axe and translation keys › C-WLI-72 keyboard only: Tab into a row and Enter opens the federation; Tab to the tabs and arrow between them | ✅ |  |
| C-WLI-73 | keyboard, axe and translation keys › C-WLI-73 axe and raw keys: the list, details tabs, create and edit forms (empty, with errors), every dialog and the toast | ✅ |  |
| C-WLI-74 | keyboard, axe and translation keys › C-WLI-74 the attribute mapping editor: Add, type in both boxes, Remove mapping, all by keyboard; the controls are named | ✅ |  |
| C-WLI-75 | server errors on load and leaving the form › C-WLI-75 after a create, the browser Back shows an empty form and sends nothing | ❌ | [UIX-264](../../../planning/backlog/14-frontend/UIX-264-workload-identity-form-keeps-submitted-values-after-back.md) |

The Playwright HTML report for this run is [`html/index.html`](html/index.html) (open it with `npx playwright show-report <dir>/html`).
