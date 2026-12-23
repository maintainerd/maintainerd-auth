# QA report

Generated 2026-12-23T07:56:50.799Z by `npm run qa:report` (web/e2e). Run status: **passed**.

Outcomes: ✅ pass, ❌ known bug (fails on a filed ticket, `knownBug()`), 💥 unexpected failure, ⚠️ flaky (passed on retry), ❓ a known-bug case that now passes (update the ticket), ⏭️ skipped.

| Area | Cases | ✅ Pass | ❌ Known bug | 💥 Fail | ⚠️ Flaky | ❓ Fixed? | ⏭️ Skipped |
|---|---|---|---|---|---|---|---|
| console/branding | 62 | 55 | 7 | 0 | 0 | 0 | 0 |
| console/identity-providers | 79 | 69 | 10 | 0 | 0 | 0 | 0 |
| console/invites | 50 | 41 | 9 | 0 | 0 | 0 | 0 |
| console/registration-flows | 75 | 68 | 7 | 0 | 0 | 0 | 0 |
| **Total** | 266 | 233 | 33 | 0 | 0 | 0 | 0 |

## Tickets filed from these cases

- [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) — server length limits count bytes: 500 Cyrillic characters pass the form and are refused with a 400
- [IDP-038](../../../planning/backlog/06-idp-users-privacy/IDP-038-invite-is-stored-before-the-mail-is-sent-and-left-pending-when-delivery-fails.md) — POST /invite stores the invitation before the mail is sent, so a delivery failure answers 500 and leaves a pending invitation
- [IDP-039](../../../planning/backlog/06-idp-users-privacy/IDP-039-second-invitation-to-the-same-address-creates-another-live-link.md) — a second invitation to the same address, in any letter case, is stored next to the pending one: two live links
- [IDP-040](../../../planning/backlog/06-idp-users-privacy/IDP-040-invite-accepts-the-address-of-an-existing-user.md) — POST /invite accepts the address of an existing user: a link is mailed that can never complete a registration
- [IDP-041](../../../planning/backlog/06-idp-users-privacy/IDP-041-invite-details-omit-the-registration-flow.md) — GET /invite/{id} omits the registration flow the list returns, so the details page says "Default registration" for a flow invitation
- [IDP-042](../../../planning/backlog/06-idp-users-privacy/IDP-042-create-identity-provider-ignores-allow-registration-false.md) — POST /identity_providers ignores allow_registration=false: the provider is created with registration allowed
- [IDP-043](../../../planning/backlog/06-idp-users-privacy/IDP-043-identity-provider-display-name-of-blanks-is-accepted.md) — a display name of blanks passes both the form and the server and is stored
- [PLT-053](../../../planning/backlog/07-platform-infra/PLT-053-branding-template-name-is-neither-required-nor-unique.md) — POST /branding accepts a template without a name (and the form requires one); duplicate names are accepted too
- [UIX-295](../../../planning/backlog/14-frontend/UIX-295-a-failed-write-is-sent-twice-mutations-retry-on-5xx.md) — mutations are retried once on a 5xx, so a failed POST that is not idempotent leaves the browser twice
- [UIX-296](../../../planning/backlog/14-frontend/UIX-296-resend-assign-roles-and-connect-client-accept-a-second-click.md) — the Assign Roles dialog of a registration flow accepts a second click while the first request is in flight (same class as UIX-226)
- [AUN-023](../../../planning/backlog/14-frontend/AUN-023-invitation-accept-page-registers-the-email-as-the-username.md) — the accept page registers with the email address as the username, which users.username refuses: POST /register/invite answers 500 "Registration failed"
- [UIX-298](../../../planning/backlog/14-frontend/UIX-298-menus-headers-and-tabs-offer-actions-the-role-cannot-perform-flows-providers-branding-invites.md) — the registration flow menus, header and Roles tab offer Edit, status, Delete, Assign Role and Remove Role to a role that only holds registration-flow:read (same class as UIX-233)
- [UIX-299](../../../planning/backlog/14-frontend/UIX-299-registration-flow-form-offers-system-roles-the-server-refuses.md) — the flow form offers system roles as flow roles; the server refuses every one of them with a 403
- [UIX-300](../../../planning/backlog/14-frontend/UIX-300-status-select-drops-focus-after-a-keyboard-choice-in-flow-and-provider-forms.md) — choosing an option in the Status select of the registration flow form with the keyboard drops focus to the page body (UIX-221 fixed the user form only)
- [UIX-301](../../../planning/backlog/14-frontend/UIX-301-assign-roles-select-all-picks-roles-the-list-hides.md) — Select All of the Assign Roles dialog selects every role of the tenant, including system and inactive roles the list hides, so the request is refused
- [UIX-302](../../../planning/backlog/14-frontend/UIX-302-flow-role-rows-and-branding-cards-nest-a-button-inside-a-button.md) — the role rows of a registration flow nest a menu button inside a clickable row: axe nested-interactive (same class as UIX-220 and UIX-234)
- [UIX-303](../../../planning/backlog/14-frontend/UIX-303-duplicate-provider-name-or-issuer-409-is-a-toast-only.md) — a duplicate provider name or issuer is answered 409 but shown only as a toast: no field carries the error (same class as UIX-224)
- [UIX-304](../../../planning/backlog/14-frontend/UIX-304-saml-email-attribute-field-is-refused-by-the-server.md) — the SAML form sends the Email Attribute as config.email_attribute, which the server refuses as an unknown key (it expects attribute_mapping)

## console/branding

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-BRD-01 | create branding template › C-BRD-01 happy path: every text field, saved as entered; the template starts inactive | ✅ |  |
| C-BRD-02 | create branding template › C-BRD-02 happy path with defaults: only a name; the console label defaults, nothing else is invented | ✅ |  |
| C-BRD-03 | create branding template › C-BRD-03 required: an empty name shows its error and the summary, sends nothing | ✅ |  |
| C-BRD-04 | create branding template › C-BRD-04 invalid formats: every URL field refuses a non-http(s) address on the field, no request | ✅ |  |
| C-BRD-05 | create branding template › C-BRD-05 the logo file: only PNG, JPEG or WebP up to 256 KB; the upload is saved and served | ✅ |  |
| C-BRD-06 | create branding template › C-BRD-06 boundaries: name 1/2/100/101 characters; company, labels and detail 255/256; URLs 2048/2049 | ✅ |  |
| C-BRD-07 | create branding template › C-BRD-07 boundaries saved by the server: a 2 and a 100 character name, 255 character company, a 2048 character URL | ✅ |  |
| C-BRD-08 | create branding template › C-BRD-08 255 multi-byte characters in the company name are accepted, as the form accepts them | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-BRD-09 | create branding template › C-BRD-09 the server enforces the same limits (crafted requests): lengths, URL schemes, layout | ✅ |  |
| C-BRD-10 | create branding template › C-BRD-10 the server requires a name, as the form does | ❌ | [PLT-053](../../../planning/backlog/07-platform-infra/PLT-053-branding-template-name-is-neither-required-nor-unique.md) |
| C-BRD-11 | create branding template › C-BRD-11 duplicate name: a second template with the same name is refused on the field, case included | ❌ | [PLT-053](../../../planning/backlog/07-platform-infra/PLT-053-branding-template-name-is-neither-required-nor-unique.md) |
| C-BRD-12 | create branding template › C-BRD-12 double submit: one POST, one template | ✅ |  |
| C-BRD-13 | create branding template › C-BRD-13 server error: the message is shown, the form keeps its values, the button is usable again | ✅ |  |
| C-BRD-14 | create branding template › C-BRD-14 refresh mid-form: the browser asks first, nothing is created | ✅ |  |
| C-BRD-15 | create branding template › C-BRD-15 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST | ✅ |  |
| C-BRD-16 | create branding template › C-BRD-16 keyboard only: type the name, Tab to Company name, submit with Enter on Create Template | ✅ |  |
| C-BRD-17 | create branding template › C-BRD-17 axe scan and raw-key check: the empty form, with the error shown, the logo upload mode and a theme section | ✅ |  |
| C-BRD-20 | edit branding template › C-BRD-20 happy path: change the name, company and links; the template stays inactive | ✅ |  |
| C-BRD-21 | edit branding template › C-BRD-21 clearing a field saves it empty; a link can be removed | ✅ |  |
| C-BRD-22 | edit branding template › C-BRD-22 required and boundary rules on edit: empty name, 101 characters, a bad URL; no PUT | ✅ |  |
| C-BRD-23 | edit branding template › C-BRD-23 renaming onto another template's name is refused on the field, the template unchanged | ❌ | [PLT-053](../../../planning/backlog/07-platform-infra/PLT-053-branding-template-name-is-neither-required-nor-unique.md) |
| C-BRD-24 | edit branding template › C-BRD-24 saving a template under its own name is fine; a double click sends one PUT | ✅ |  |
| C-BRD-25 | edit branding template › C-BRD-25 server error on update: shown, the edit stays in the form | ✅ |  |
| C-BRD-26 | edit branding template › C-BRD-26 an unknown template id shows "Branding not found", no crash, no raw keys | ✅ |  |
| C-BRD-27 | edit branding template › C-BRD-27 back with an unsaved edit asks first; saving, then reloading shows the saved value | ✅ |  |
| C-BRD-28 | edit branding template › C-BRD-28 a system template: the name is fixed and the form says the template cannot be deleted | ✅ |  |
| C-BRD-29 | edit branding template › C-BRD-29 axe scan and raw-key check: the edit form and the discard dialog | ✅ |  |
| C-BRD-30 | themes grid › C-BRD-30 search finds a template by name and by company; a miss shows "No matching templates" | ✅ |  |
| C-BRD-31 | themes grid › C-BRD-31 the empty grid says "No branding templates" | ✅ |  |
| C-BRD-32 | themes grid › C-BRD-32 a card shows the name, the company, the layout and an Active or Inactive badge; system templates are marked | ✅ |  |
| C-BRD-33 | themes grid › C-BRD-33 the card menu offers only what is valid for the template (custom, system) | ✅ |  |
| C-BRD-34 | themes grid › C-BRD-34 the server refuses what the menu hides: a system template cannot be deleted | ✅ |  |
| C-BRD-35 | themes grid › C-BRD-35 a card opens the details page; back returns to the same filtered grid | ✅ |  |
| C-BRD-36 | themes grid › C-BRD-36 keyboard only: Tab reaches the search, then New Template; Enter opens the form | ✅ |  |
| C-BRD-37 | themes grid › C-BRD-37 axe scan and raw-key check: the grid and a card menu | ❌ | [UIX-302](../../../planning/backlog/14-frontend/UIX-302-flow-role-rows-and-branding-cards-nest-a-button-inside-a-button.md) |
| C-BRD-40 | template details and delete › C-BRD-40 the header and tabs show the type, status, assets, login template and theme tokens | ✅ |  |
| C-BRD-41 | template details and delete › C-BRD-41 the details of a system template say so and offer Restore, not Delete | ✅ |  |
| C-BRD-42 | template details and delete › C-BRD-42 delete from the card: the button waits for the exact name; toast, gone from the grid and the API | ✅ |  |
| C-BRD-43 | template details and delete › C-BRD-43 delete from the details header lands on the themes grid | ✅ |  |
| C-BRD-44 | template details and delete › C-BRD-44 deleting a template a client uses returns the client to the tenant's active branding | ✅ |  |
| C-BRD-45 | template details and delete › C-BRD-45 server error on delete: shown, nothing claims success, the template is kept | ✅ |  |
| C-BRD-46 | template details and delete › C-BRD-46 a real 4xx on delete (template deleted elsewhere) is shown to the user | ✅ |  |
| C-BRD-47 | template details and delete › C-BRD-47 reload with the delete dialog open closes it and writes nothing; back after deleting sends no second DELETE | ✅ |  |
| C-BRD-48 | template details and delete › C-BRD-48 axe scan and raw-key check: the delete dialog and the header menu | ✅ |  |
| C-BRD-60 | activate and restore › C-BRD-60 activate from the card: the dialog says what happens; Cancel writes nothing; the toast, the badges and the API follow | ✅ |  |
| C-BRD-61 | activate and restore › C-BRD-61 activate from the details header; the active template offers no second activation | ✅ |  |
| C-BRD-62 | activate and restore › C-BRD-62 the hosted login shows the active theme: its identity label and details appear on the sign-in page; the previous theme returns with it | ✅ |  |
| C-BRD-63 | activate and restore › C-BRD-63 the console shows the active theme's logo label in its top bar | ✅ |  |
| C-BRD-64 | activate and restore › C-BRD-64 restore defaults on a system template: the dialog explains it; the edit is undone, the active selection kept | ✅ |  |
| C-BRD-65 | activate and restore › C-BRD-65 restore is for system templates only: the server refuses a custom template | ✅ |  |
| C-BRD-66 | activate and restore › C-BRD-66 server errors on activate and restore: shown, nothing claims success, nothing changes | ✅ |  |
| C-BRD-67 | activate and restore › C-BRD-67 a real 4xx on activate (template deleted elsewhere) is shown to the user | ✅ |  |
| C-BRD-68 | activate and restore › C-BRD-68 keyboard only: in the card menu the keys reach Set as Active; Enter confirms, Escape cancels and writes nothing | ✅ |  |
| C-BRD-69 | activate and restore › C-BRD-69 axe scan and raw-key check: the Set as Active and the Restore Defaults dialogs | ✅ |  |
| C-BRD-80 | permission denied for a lesser role › C-BRD-80 a branding:read-only admin sees the grid but not New Template; the create and edit routes are refused | ✅ |  |
| C-BRD-81 | permission denied for a lesser role › C-BRD-81 a branding:read-only admin is not offered Edit, Set as Active, Restore or Delete | ❌ | [UIX-298](../../../planning/backlog/14-frontend/UIX-298-menus-headers-and-tabs-offer-actions-the-role-cannot-perform-flows-providers-branding-invites.md) |
| C-BRD-82 | permission denied for a lesser role › C-BRD-82 writes from a branding:read-only session are refused by the server (403), nothing changes | ✅ |  |
| C-BRD-83 | permission denied for a lesser role › C-BRD-83 activating is its own permission: branding:update cannot activate, branding:activate can; neither can delete | ✅ |  |
| C-BRD-84 | permission denied for a lesser role › C-BRD-84 a user with no branding permissions cannot read templates either; the route says so | ✅ |  |
| C-BRD-85 | permission denied for a lesser role › C-BRD-85 axe scan of the read-only grid | ❌ | [UIX-302](../../../planning/backlog/14-frontend/UIX-302-flow-role-rows-and-branding-cards-nest-a-button-inside-a-button.md) |
| C-BRD-90 | cross-tenant isolation › C-BRD-90 another tenant's template is not found in this console and is absent from the list; every request answers 404 and nothing changes | ✅ |  |
| C-BRD-91 | cross-tenant isolation › C-BRD-91 the other tenant has its own system templates with the same names; this tenant's are untouched by its activations | ✅ |  |

## console/identity-providers

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-IDP-01 | create identity provider › C-IDP-01 happy path: an Auth0 provider with every field, saved as entered; the secret is never returned | ✅ |  |
| C-IDP-02 | create identity provider › C-IDP-02 happy path: an inactive Google provider needs only its names, no connection details | ✅ |  |
| C-IDP-03 | create identity provider › C-IDP-03 happy path: a GitHub provider takes its OAuth2 endpoints instead of an issuer, and has no token federation | ✅ |  |
| C-IDP-04 | create identity provider › C-IDP-04 happy path: a SAML provider with SSO URL, entity id and certificate | ✅ |  |
| C-IDP-05 | create identity provider › C-IDP-05 required fields empty: each required field of an active Auth0 provider has its error, the summary counts them, no request | ✅ |  |
| C-IDP-06 | create identity provider › C-IDP-06 required: an active SAML provider needs SSO URL, entity id and certificate; an active GitHub provider its endpoints | ✅ |  |
| C-IDP-07 | create identity provider › C-IDP-07 the name field keeps what a provider name can be: capitals are lower-cased, spaces and symbols dropped | ✅ |  |
| C-IDP-08 | create identity provider › C-IDP-08 invalid formats: name hyphens, https-only issuer, a Google issuer on another host, bad email domains and scopes; no request | ✅ |  |
| C-IDP-09 | create identity provider › C-IDP-09 invalid SAML values: an http SSO URL and a certificate that is not PEM are refused on the field, no request | ✅ |  |
| C-IDP-10 | create identity provider › C-IDP-10 token federation needs an issuer and at least one audience; it is not offered for GitHub | ✅ |  |
| C-IDP-11 | create identity provider › C-IDP-11 boundaries: name 2/3/50/51 and display name 1/2/100/101 characters | ✅ |  |
| C-IDP-12 | create identity provider › C-IDP-12 boundaries saved by the server: 3 and 50 character names, 2 and 100 character display names | ✅ |  |
| C-IDP-13 | create identity provider › C-IDP-13 a 100 character multi-byte display name is accepted, as the form accepts it | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-IDP-14 | create identity provider › C-IDP-14 the server enforces the same rules (crafted requests) | ✅ |  |
| C-IDP-15 | create identity provider › C-IDP-15 duplicate name: refused on the Name field with a 409, nothing created | ❌ | [UIX-303](../../../planning/backlog/14-frontend/UIX-303-duplicate-provider-name-or-issuer-409-is-a-toast-only.md) |
| C-IDP-16 | create identity provider › C-IDP-16 the built-in provider's name is taken; the same issuer and client id twice are two providers; a display name is not unique | ✅ |  |
| C-IDP-17 | create identity provider › C-IDP-17 double submit: one POST, one provider | ✅ |  |
| C-IDP-18 | create identity provider › C-IDP-18 server error: the message is shown, the form keeps its values, the button is usable again | ✅ |  |
| C-IDP-19 | create identity provider › C-IDP-19 refresh mid-form: the browser asks first, nothing is created | ✅ |  |
| C-IDP-20 | create identity provider › C-IDP-20 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST | ✅ |  |
| C-IDP-21 | create identity provider › C-IDP-21 keyboard only: Tab through name, display name, provider, status and submit an inactive provider with Enter | ✅ |  |
| C-IDP-22 | create identity provider › C-IDP-22 keyboard only: choosing a status or a provider with the keys keeps focus on the select | ❌ | [UIX-300](../../../planning/backlog/14-frontend/UIX-300-status-select-drops-focus-after-a-keyboard-choice-in-flow-and-provider-forms.md) |
| C-IDP-23 | create identity provider › C-IDP-23 axe scan and raw-key check: the form for every provider kind, with errors | ✅ |  |
| C-IDP-24 | create identity provider › C-IDP-24 "Allow registration" switched off on the form is saved as off | ❌ | [IDP-042](../../../planning/backlog/06-idp-users-privacy/IDP-042-create-identity-provider-ignores-allow-registration-false.md) |
| C-IDP-25 | create identity provider › C-IDP-25 a duplicate issuer is refused on the Issuer field with a 409; the issuer is unique per tenant | ❌ | [UIX-303](../../../planning/backlog/14-frontend/UIX-303-duplicate-provider-name-or-issuer-409-is-a-toast-only.md) |
| C-IDP-26 | create identity provider › C-IDP-26 a whitespace-only display name is refused by the form and by the server | ❌ | [IDP-043](../../../planning/backlog/06-idp-users-privacy/IDP-043-identity-provider-display-name-of-blanks-is-accepted.md) |
| C-IDP-27 | create identity provider › C-IDP-27 a SAML provider with an Email Attribute is saved with it | ❌ | [UIX-304](../../../planning/backlog/14-frontend/UIX-304-saml-email-attribute-field-is-refused-by-the-server.md) |
| C-IDP-30 | edit identity provider › C-IDP-30 happy path: change the display name, status, registration policy and scopes | ✅ |  |
| C-IDP-31 | edit identity provider › C-IDP-31 a blank client secret keeps the stored one: the provider stays valid and active after an edit | ✅ |  |
| C-IDP-32 | edit identity provider › C-IDP-32 required and boundary rules on edit: empty name, 51 characters, empty issuer, 101-character display name; no PUT | ✅ |  |
| C-IDP-33 | edit identity provider › C-IDP-33 renaming onto another provider's name: 409 on the Name field, the provider unchanged | ❌ | [UIX-303](../../../planning/backlog/14-frontend/UIX-303-duplicate-provider-name-or-issuer-409-is-a-toast-only.md) |
| C-IDP-34 | edit identity provider › C-IDP-34 saving a provider under its own name is not a duplicate; a double click sends one PUT | ✅ |  |
| C-IDP-35 | edit identity provider › C-IDP-35 server error on update: shown, the edit stays in the form | ✅ |  |
| C-IDP-36 | edit identity provider › C-IDP-36 an unknown provider id shows "Identity provider not found" on the page and on the edit form | ✅ |  |
| C-IDP-37 | edit identity provider › C-IDP-37 back with an unsaved edit asks first; saving, then reloading shows the saved value | ✅ |  |
| C-IDP-38 | edit identity provider › C-IDP-38 the built-in system provider: the form warns, fields are disabled and Update cannot be pressed | ✅ |  |
| C-IDP-39 | edit identity provider › C-IDP-39 axe scan and raw-key check: the edit form and the discard dialog | ✅ |  |
| C-IDP-50 | provider status and delete › C-IDP-50 deactivate from the row: the dialog explains the effect; Cancel writes nothing; toast, badge, saved | ✅ |  |
| C-IDP-51 | provider status and delete › C-IDP-51 activate from the row: double click sends one PUT; toast, badge, saved | ✅ |  |
| C-IDP-52 | provider status and delete › C-IDP-52 deactivate and activate from the details header; the badge follows | ✅ |  |
| C-IDP-53 | provider status and delete › C-IDP-53 activating a provider whose connection is incomplete is refused by the server | ✅ |  |
| C-IDP-54 | provider status and delete › C-IDP-54 the row menu offers only what is valid for the provider (custom active, custom inactive, built-in system) | ✅ |  |
| C-IDP-55 | provider status and delete › C-IDP-55 the server refuses what the menu hides: the built-in provider cannot be deactivated, edited into something else or deleted | ✅ |  |
| C-IDP-56 | provider status and delete › C-IDP-56 the status is shown as a translated label, not the raw enum | ✅ |  |
| C-IDP-57 | provider status and delete › C-IDP-57 delete from the row: the button waits for the exact name; toast, gone from the list and the API | ✅ |  |
| C-IDP-58 | provider status and delete › C-IDP-58 delete from the details header lands on the listing; the name is free again | ✅ |  |
| C-IDP-59 | provider status and delete › C-IDP-59 deleting a provider that clients use removes the connection and keeps the clients | ✅ |  |
| C-IDP-60 | provider status and delete › C-IDP-60 server errors on activate, deactivate and delete: shown, nothing claims success, the provider is unchanged | ✅ |  |
| C-IDP-61 | provider status and delete › C-IDP-61 a real 4xx on status (provider deleted elsewhere) is shown to the user | ✅ |  |
| C-IDP-62 | provider status and delete › C-IDP-62 reload with a confirm dialog open closes it and writes nothing; back after deleting sends no second DELETE | ✅ |  |
| C-IDP-63 | provider status and delete › C-IDP-63 keyboard only: open the row menu, choose Deactivate, Escape closes the dialog and focus stays on the page | ✅ |  |
| C-IDP-64 | provider status and delete › C-IDP-64 axe scan and raw-key check: the delete dialog and the header menu | ✅ |  |
| C-IDP-65 | provider status and delete › C-IDP-65 axe scan and raw-key check: the Deactivate and Activate dialogs | ✅ |  |
| C-IDP-70 | identity providers listing › C-IDP-70 search finds a provider by name and display name; a miss shows the empty state | ✅ |  |
| C-IDP-71 | identity providers listing › C-IDP-71 the Status, Type and Provider filters narrow the list and survive a reload | ✅ |  |
| C-IDP-72 | identity providers listing › C-IDP-72 a row shows the display name, a System badge for the built-in provider, the provider and the status | ✅ |  |
| C-IDP-73 | identity providers listing › C-IDP-73 a row opens the details page; back returns to the same filtered list | ✅ |  |
| C-IDP-74 | identity providers listing › C-IDP-74 keyboard only: Tab reaches search, then New Provider; Enter opens the form | ✅ |  |
| C-IDP-75 | identity providers listing › C-IDP-75 axe scan and raw-key check: the listing and its row menu | ✅ |  |
| C-IDP-80 | identity provider details › C-IDP-80 the header and the Connection tab show the identifiers, the issuer, the callback URL and the connection fields | ✅ |  |
| C-IDP-81 | identity provider details › C-IDP-81 the Configuration and Connected Clients tabs render and survive a reload with their tab | ✅ |  |
| C-IDP-82 | identity provider details › C-IDP-82 a SAML provider shows its service provider details; Copy XML and Download are offered, a failed load can be retried | ✅ |  |
| C-IDP-83 | identity provider details › C-IDP-83 an unknown provider id shows "Identity Provider not found", no crash, no raw keys | ✅ |  |
| C-IDP-90 | connected clients › C-IDP-90 connect a client: the dialog lists clients, Connect is disabled until one is ticked; toast, row, the client holds the connection | ✅ |  |
| C-IDP-91 | connected clients › C-IDP-91 Select All and Deselect All move every listed client; the count follows | ✅ |  |
| C-IDP-92 | connected clients › C-IDP-92 disconnect: the dialog explains it; Cancel writes nothing; Disconnect answers with a toast; the client is kept | ✅ |  |
| C-IDP-93 | connected clients › C-IDP-93 server errors on connect and disconnect: shown, nothing claims success, nothing changes | ✅ |  |
| C-IDP-94 | connected clients › C-IDP-94 keyboard only: open the connect dialog with Enter and close it with Escape; focus returns to the button | ✅ |  |
| C-IDP-95 | test connection › C-IDP-95 Test Connection with a passing probe lists every check as passed; with a failing one, the failed checks and their errors | ✅ |  |
| C-IDP-96 | test connection › C-IDP-96 Test Connection against an issuer the server cannot reach shows a failure, not a success; a 500 is shown too | ✅ |  |
| C-IDP-97 | connected clients › C-IDP-97 double click Connect: one POST per client | ❌ | [UIX-296](../../../planning/backlog/14-frontend/UIX-296-resend-assign-roles-and-connect-client-accept-a-second-click.md) |
| C-IDP-110 | permission denied for a lesser role › C-IDP-110 an idp:read-only admin sees the list but not New Provider; the create and edit routes are refused | ✅ |  |
| C-IDP-111 | permission denied for a lesser role › C-IDP-111 an idp:read-only admin is not offered Edit, status, Delete, Connect a client or Disconnect | ❌ | [UIX-298](../../../planning/backlog/14-frontend/UIX-298-menus-headers-and-tabs-offer-actions-the-role-cannot-perform-flows-providers-branding-invites.md) |
| C-IDP-112 | permission denied for a lesser role › C-IDP-112 writes from an idp:read-only session are refused by the server (403), nothing changes | ✅ |  |
| C-IDP-113 | permission denied for a lesser role › C-IDP-113 a user with no provider permissions cannot read providers either; the route says so | ✅ |  |
| C-IDP-114 | permission denied for a lesser role › C-IDP-114 an idp:create admin cannot use Test Connection as a probe without the permission: the route needs idp:create | ✅ |  |
| C-IDP-115 | permission denied for a lesser role › C-IDP-115 axe scan of the read-only listing | ✅ |  |
| C-IDP-120 | cross-tenant isolation › C-IDP-120 another tenant's provider is not found in this console: details, edit; every request answers 404 and nothing changes | ✅ |  |
| C-IDP-121 | cross-tenant isolation › C-IDP-121 another tenant's client cannot be connected to this tenant's provider; names and issuers are unique per tenant | ✅ |  |

## console/invites

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-INV-01 | invite form › C-INV-01 happy path: send an invitation; toast, listed as pending, the mail carries the signed link | ✅ |  |
| C-INV-02 | invite form › C-INV-02 required: an empty email shows its own error and the summary, sends nothing | ✅ |  |
| C-INV-03 | invite form › C-INV-03 invalid formats: each malformed address is refused on the field, nothing is sent | ✅ |  |
| C-INV-04 | invite form › C-INV-04 boundaries: a 100 character address is sent and saved; 101 is refused; padding is trimmed | ✅ |  |
| C-INV-05 | invite form › C-INV-05 the server enforces the same limits (crafted requests): length 2 and 101, no @, blank, a space, a non-ASCII local part | ✅ |  |
| C-INV-06 | invite form › C-INV-06 double click Send Invite: one POST, one invitation, one mail | ✅ |  |
| C-INV-07 | invite form › C-INV-07 server error: the toast says so, the form keeps the address and can be sent again | ✅ |  |
| C-INV-08 | invite form › C-INV-08 a real 4xx (101 characters) is shown to the user and nothing claims success | ✅ |  |
| C-INV-09 | invite form › C-INV-09 a delivery failure is reported and leaves no pending invitation behind | ❌ | [IDP-038](../../../planning/backlog/06-idp-users-privacy/IDP-038-invite-is-stored-before-the-mail-is-sent-and-left-pending-when-delivery-fails.md) |
| C-INV-10 | invite form › C-INV-10 a failed Send Invite is sent once: the console does not replay a write after a 5xx | ❌ | [UIX-295](../../../planning/backlog/14-frontend/UIX-295-a-failed-write-is-sent-twice-mutations-retry-on-5xx.md) |
| C-INV-11 | invite form › C-INV-11 inviting an address that already has a pending invitation does not create a second live link | ❌ | [IDP-039](../../../planning/backlog/06-idp-users-privacy/IDP-039-second-invitation-to-the-same-address-creates-another-live-link.md) |
| C-INV-12 | invite form › C-INV-12 refresh mid-form: the browser asks first and nothing is sent | ✅ |  |
| C-INV-13 | invite form › C-INV-13 back mid-form: "Discard changes?" keeps or drops the address; back after sending sends no second invitation | ✅ |  |
| C-INV-14 | invite form › C-INV-14 keyboard only: type the address, Tab through the fields and press Enter on Send Invite | ✅ |  |
| C-INV-15 | invite form › C-INV-15 keyboard only: the registration flow select opens, moves and closes with the keys and keeps focus | ✅ |  |
| C-INV-16 | invite form › C-INV-16 axe scan and raw-key check: the empty form, with the error shown, and the email-not-configured alert | ✅ |  |
| C-INV-17 | invite form › C-INV-17 without a mail provider the form warns and offers "Configure email delivery" | ✅ |  |
| C-INV-18 | invite form › C-INV-18 an address differing only by case is the same address | ❌ | [IDP-039](../../../planning/backlog/06-idp-users-privacy/IDP-039-second-invitation-to-the-same-address-creates-another-live-link.md) |
| C-INV-19 | invite form › C-INV-19 inviting an address that already belongs to a user of the tenant is refused | ❌ | [IDP-040](../../../planning/backlog/06-idp-users-privacy/IDP-040-invite-accepts-the-address-of-an-existing-user.md) |
| C-INV-20 | invitations listing › C-INV-20 search finds an invitation by address; a miss shows the empty state | ✅ |  |
| C-INV-21 | invitations listing › C-INV-21 the status filter narrows the list and survives a reload | ✅ |  |
| C-INV-22 | invitations listing › C-INV-22 the empty list says "No invitations yet" | ✅ |  |
| C-INV-23 | invitations listing › C-INV-23 every status is a translated label and only a pending invitation offers Resend and Revoke | ✅ |  |
| C-INV-24 | invitations listing › C-INV-24 a row opens the details page; back returns to the same filtered list | ✅ |  |
| C-INV-25 | invitations listing › C-INV-25 keyboard only: Tab reaches search, then Invite User; Enter opens /invites/create | ✅ |  |
| C-INV-30 | invitation details › C-INV-30 a pending invitation shows its address, status, flow, dates and the Resend action | ✅ |  |
| C-INV-31 | invitation details › C-INV-31 an unknown invitation id shows "Invitation not found", no crash, no raw keys | ✅ |  |
| C-INV-32 | invitation details › C-INV-32 a revoked invitation has no actions on its details page | ✅ |  |
| C-INV-40 | resend and revoke › C-INV-40 resend from the row: no confirm, the toast, a second mail with a fresh link | ✅ |  |
| C-INV-41 | resend and revoke › C-INV-41 resend from the details header; a double click sends one POST and one mail | ❌ | [UIX-296](../../../planning/backlog/14-frontend/UIX-296-resend-assign-roles-and-connect-client-accept-a-second-click.md) |
| C-INV-42 | resend and revoke › C-INV-42 revoke from the row: the dialog names the address; Cancel writes nothing; Revoke answers with a toast, the badge and the API | ✅ |  |
| C-INV-43 | resend and revoke › C-INV-43 revoke from the details header; a double click on Revoke sends one DELETE | ✅ |  |
| C-INV-44 | resend and revoke › C-INV-44 a revoked invitation cannot be revoked or resent again: the API answers a 4xx | ✅ |  |
| C-INV-45 | resend and revoke › C-INV-45 server error on resend and on revoke: shown, nothing claims success, the invitation stays pending | ✅ |  |
| C-INV-46 | resend and revoke › C-INV-46 a real 4xx on resend (already revoked elsewhere) is shown to the user | ✅ |  |
| C-INV-47 | resend and revoke › C-INV-47 reload with the revoke dialog open closes it and writes nothing; Back after revoking sends no second DELETE | ✅ |  |
| C-INV-48 | resend and revoke › C-INV-48 keyboard only: open the row menu, choose Revoke, scan the dialog, Escape cancels and writes nothing | ✅ |  |
| C-INV-49 | resend and revoke › C-INV-49 axe scan and raw-key check: the listing, the row menu and the details menu | ✅ |  |
| C-INV-50 | resend and revoke › C-INV-50 keyboard only: after Escape on the revoke dialog focus stays on the page, not on the body | ✅ |  |
| C-INV-60 | accepting an invitation › C-INV-60 accept in the identity app: the invitee sets a password and is sent to the flow's callback | ❌ | [AUN-023](../../../planning/backlog/14-frontend/AUN-023-invitation-accept-page-registers-the-email-as-the-username.md) |
| C-INV-61 | accepting an invitation › C-INV-61 a revoked invitation's link stops working; a resent invitation's old link too | ✅ |  |
| C-INV-62 | accepting an invitation › C-INV-62 the registration flow select lists only active flows and its client's redirect URIs; a callback of another client is refused | ✅ |  |
| C-INV-63 | accepting an invitation › C-INV-63 a flow invitation is sent from the form: the flow and the chosen callback are saved with it | ✅ |  |
| C-INV-64 | accepting an invitation › C-INV-64 an accepted invitation: the user exists, verified, with the invited roles; the console shows it accepted; the link is spent | ✅ |  |
| C-INV-65 | accepting an invitation › C-INV-65 the details page of a flow invitation names the flow, as the listing does | ❌ | [IDP-041](../../../planning/backlog/06-idp-users-privacy/IDP-041-invite-details-omit-the-registration-flow.md) |
| C-INV-80 | permission denied for a lesser role › C-INV-80 an admin without user:invite is refused /invites, /invites/create and an invitation's page; the server answers 403 to every request | ✅ |  |
| C-INV-81 | permission denied for a lesser role › C-INV-81 the Invitations tab is not offered to an admin without user:invite | ❌ | [UIX-298](../../../planning/backlog/14-frontend/UIX-298-menus-headers-and-tabs-offer-actions-the-role-cannot-perform-flows-providers-branding-invites.md) |
| C-INV-82 | permission denied for a lesser role › C-INV-82 an inviter cannot hand out roles they do not hold: a flow with a role the inviter lacks is refused | ✅ |  |
| C-INV-90 | cross-tenant isolation › C-INV-90 another tenant's invitation is not found in this console: details, list, search; every request answers 404 and nothing changes | ✅ |  |
| C-INV-91 | cross-tenant isolation › C-INV-91 an invitation cannot name another tenant's registration flow | ✅ |  |

## console/registration-flows

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-REG-01 | create registration flow › C-REG-01 happy path: every field and a role, saved as entered, the details page opens | ✅ |  |
| C-REG-02 | create registration flow › C-REG-02 happy path with defaults: only name and client; Active, no roles, username and password only | ✅ |  |
| C-REG-03 | create registration flow › C-REG-03 required fields empty: Name and Client each show their error, the summary counts two, no request | ✅ |  |
| C-REG-04 | create registration flow › C-REG-04 the name field turns what is typed into a slug: spaces become hyphens, capitals are lower-cased, other characters drop | ✅ |  |
| C-REG-05 | create registration flow › C-REG-05 invalid name patterns: a leading, trailing or doubled separator is refused on the field, no request | ✅ |  |
| C-REG-06 | create registration flow › C-REG-06 boundaries: name 1/2/100/101 characters; description 500/501; whitespace-only name | ✅ |  |
| C-REG-07 | create registration flow › C-REG-07 boundaries saved by the server: a 2 and a 100 character name, a 500 character description | ✅ |  |
| C-REG-09 | create registration flow › C-REG-09 a one character name: the form asks for two, the server accepts one (the limits differ) | ✅ |  |
| C-REG-10 | create registration flow › C-REG-10 duplicate name: refused on the Name field with a 409, nothing created | ✅ |  |
| C-REG-11 | create registration flow › C-REG-11 the name is unique per tenant: another flow's name cannot be taken, a system flow's name either | ✅ |  |
| C-REG-12 | create registration flow › C-REG-12 double submit: one POST, one flow | ✅ |  |
| C-REG-13 | create registration flow › C-REG-13 server error: the message is shown, the form keeps its values, the button is usable again | ✅ |  |
| C-REG-14 | create registration flow › C-REG-14 a role the server refuses (a system role) is shown to the user, the form keeps its values | ❌ | [UIX-299](../../../planning/backlog/14-frontend/UIX-299-registration-flow-form-offers-system-roles-the-server-refuses.md) |
| C-REG-15 | create registration flow › C-REG-15 a real 4xx (system role chosen, if it is offered) is shown on the form and nothing is created | ✅ |  |
| C-REG-16 | create registration flow › C-REG-16 refresh mid-form: the browser asks first, nothing is created | ✅ |  |
| C-REG-17 | create registration flow › C-REG-17 back mid-form: "Discard changes?" keeps or drops the edit; back after create sends no second POST | ✅ |  |
| C-REG-18 | create registration flow › C-REG-18 keyboard only: name, status, description, switch and checkboxes reachable in order; Enter on Create submits | ✅ |  |
| C-REG-19 | create registration flow › C-REG-19 keyboard only: the status select opens and closes with the keys and keeps focus | ❌ | [UIX-300](../../../planning/backlog/14-frontend/UIX-300-status-select-drops-focus-after-a-keyboard-choice-in-flow-and-provider-forms.md) |
| C-REG-20 | create registration flow › C-REG-20 axe scan and raw-key check: the empty form, with errors, with the client list open | ✅ |  |
| C-REG-21 | client select › C-REG-21 the picked client stays visible in the Client select, also when the unfiltered list does not contain it | ✅ |  |
| C-REG-22 | create registration flow › C-REG-22 a description of 500 multi-byte characters is accepted, as the form accepts it | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-REG-23 | create registration flow › C-REG-23 the server enforces the same rules (crafted requests): name, description, status, client, fields, roles | ✅ |  |
| C-REG-30 | edit registration flow › C-REG-30 happy path: change the description, status, verification and required fields, saved | ✅ |  |
| C-REG-31 | edit registration flow › C-REG-31 saving without changes keeps the stored behaviour: verification, required fields and roles are not wiped | ✅ |  |
| C-REG-32 | edit registration flow › C-REG-32 rename: the new name is saved and the rename warning is shown first | ✅ |  |
| C-REG-33 | edit registration flow › C-REG-33 required and boundary rules on edit: empty name, 101 characters, 501-character description; no PUT | ✅ |  |
| C-REG-34 | edit registration flow › C-REG-34 renaming onto another flow's name: 409 on the Name field, the flow unchanged | ✅ |  |
| C-REG-35 | edit registration flow › C-REG-35 saving a flow under its own name is not a duplicate | ✅ |  |
| C-REG-36 | edit registration flow › C-REG-36 double click Update Registration Flow: one PUT | ✅ |  |
| C-REG-37 | edit registration flow › C-REG-37 server error on update: shown, the edit stays in the form | ✅ |  |
| C-REG-38 | edit registration flow › C-REG-38 an unknown flow id shows "Registration flow not found" on the page and on the edit form | ✅ |  |
| C-REG-39 | edit registration flow › C-REG-39 back with an unsaved edit asks first; saving, then reloading shows the saved value | ✅ |  |
| C-REG-40 | edit registration flow › C-REG-40 a system flow: the name is fixed, the form warns and Update is disabled | ✅ |  |
| C-REG-41 | edit registration flow › C-REG-41 keyboard only: Tab to Description, replace, Enter on Update | ✅ |  |
| C-REG-42 | edit registration flow › C-REG-42 axe scan and raw-key check: the edit form and the discard dialog | ✅ |  |
| C-REG-50 | flow status and delete › C-REG-50 deactivate from the row: confirm dialog, toast, badge, saved; an inactive flow cannot be named by an invitation | ✅ |  |
| C-REG-51 | flow status and delete › C-REG-51 activate from the row: toast, badge, saved | ✅ |  |
| C-REG-52 | flow status and delete › C-REG-52 deactivate and activate from the details header; the badge follows | ✅ |  |
| C-REG-53 | flow status and delete › C-REG-53 the row menu offers only what is valid for the flow (custom active, custom inactive, system) | ✅ |  |
| C-REG-54 | flow status and delete › C-REG-54 the server refuses what the menu hides: a system flow cannot be deactivated, changed or deleted | ✅ |  |
| C-REG-55 | flow status and delete › C-REG-55 the status is shown as a translated label, not the raw enum | ✅ |  |
| C-REG-56 | flow status and delete › C-REG-56 delete from the row: the button waits for the exact name; toast, gone from the list and the API | ✅ |  |
| C-REG-57 | flow status and delete › C-REG-57 delete from the details header lands on the listing | ✅ |  |
| C-REG-58 | flow status and delete › C-REG-58 a deleted flow's name is free again | ✅ |  |
| C-REG-59 | flow status and delete › C-REG-59 server errors on activate, deactivate and delete: shown, nothing claims success, the flow is unchanged | ✅ |  |
| C-REG-60 | flow status and delete › C-REG-60 a real 4xx on status (flow deleted elsewhere) is shown to the user | ✅ |  |
| C-REG-61 | flow status and delete › C-REG-61 reload with a confirm dialog open closes it and writes nothing; back after deleting sends no second DELETE | ✅ |  |
| C-REG-62 | flow status and delete › C-REG-62 keyboard only: open the row menu, choose Deactivate, Escape closes the dialog and focus stays on the page | ✅ |  |
| C-REG-63 | flow status and delete › C-REG-63 axe scan and raw-key check: the delete dialog and the header menu | ✅ |  |
| C-REG-65 | flow status and delete › C-REG-65 axe scan and raw-key check: the Deactivate and Activate dialogs | ✅ |  |
| C-REG-70 | flow roles › C-REG-70 assign a role: the dialog lists custom roles only, the toast, the row, the API | ✅ |  |
| C-REG-71 | flow roles › C-REG-71 nothing selected: Assign Roles is disabled, so no request can be sent | ✅ |  |
| C-REG-72 | flow roles › C-REG-72 Select All selects the roles that are listed, and only those; Deselect All clears them | ❌ | [UIX-301](../../../planning/backlog/14-frontend/UIX-301-assign-roles-select-all-picks-roles-the-list-hides.md) |
| C-REG-73 | flow roles › C-REG-73 remove a role: the dialog names it, Cancel writes nothing, Remove answers with a toast and the API | ✅ |  |
| C-REG-74 | flow roles › C-REG-74 server error on assign and on remove: shown, nothing claims success, nothing changes | ✅ |  |
| C-REG-75 | flow roles › C-REG-75 the server holds the rules the dialog states: system roles, a 51-role payload, an unknown role and a duplicate are refused | ✅ |  |
| C-REG-76 | flow roles › C-REG-76 axe scan and raw-key check: the Roles tab with a role and the row menu | ❌ | [UIX-302](../../../planning/backlog/14-frontend/UIX-302-flow-role-rows-and-branding-cards-nest-a-button-inside-a-button.md) |
| C-REG-77 | flow roles › C-REG-77 double click Assign Roles: one POST | ❌ | [UIX-296](../../../planning/backlog/14-frontend/UIX-296-resend-assign-roles-and-connect-client-accept-a-second-click.md) |
| C-REG-90 | registration flows listing › C-REG-90 search finds a flow by name and by description; a miss shows the empty state | ✅ |  |
| C-REG-91 | registration flows listing › C-REG-91 the Status and Type filters narrow the list and survive a reload | ✅ |  |
| C-REG-92 | registration flows listing › C-REG-92 a row shows the name, a System badge for the system flow, the description and a copy button | ✅ |  |
| C-REG-93 | registration flows listing › C-REG-93 a row opens the details page; back returns to the same filtered list | ✅ |  |
| C-REG-94 | registration flows listing › C-REG-94 keyboard only: Tab reaches search, then New Registration Flow; Enter opens the form | ✅ |  |
| C-REG-95 | registration flows listing › C-REG-95 axe scan and raw-key check: the listing and its row menu | ✅ |  |
| C-REG-100 | registration flow details and link › C-REG-100 the header and the Overview tab show the client, status, behaviour and the registration link | ✅ |  |
| C-REG-102 | registration flow details and link › C-REG-102 a system flow has no registration link and says why | ✅ |  |
| C-REG-103 | registration flow details and link › C-REG-103 the Roles tab and the active tab survive a reload | ✅ |  |
| C-REG-110 | permission denied for a lesser role › C-REG-110 a registration-flow:read-only admin sees the list but not New Registration Flow; the create and edit routes are refused | ✅ |  |
| C-REG-111 | permission denied for a lesser role › C-REG-111 a registration-flow:read-only admin is not offered Edit, status, Delete, Assign Role or Remove Role | ❌ | [UIX-298](../../../planning/backlog/14-frontend/UIX-298-menus-headers-and-tabs-offer-actions-the-role-cannot-perform-flows-providers-branding-invites.md) |
| C-REG-112 | permission denied for a lesser role › C-REG-112 writes from a registration-flow:read-only session are refused by the server (403), nothing changes | ✅ |  |
| C-REG-113 | permission denied for a lesser role › C-REG-113 a user with no flow permissions cannot read flows either; the route says so | ✅ |  |
| C-REG-114 | permission denied for a lesser role › C-REG-114 a lesser admin cannot grant a flow a role they lack, or raise their own access through a flow | ✅ |  |
| C-REG-115 | permission denied for a lesser role › C-REG-115 axe scan of the read-only listing | ✅ |  |
| C-REG-120 | cross-tenant isolation › C-REG-120 another tenant's flow is not found in this console: details, edit; every request answers 404 and nothing changes | ✅ |  |
| C-REG-121 | cross-tenant isolation › C-REG-121 a flow cannot be built on another tenant's client, or given another tenant's role | ✅ |  |

The Playwright HTML report for this run is [`html/index.html`](html/index.html) (open it with `npx playwright show-report <dir>/html`).
