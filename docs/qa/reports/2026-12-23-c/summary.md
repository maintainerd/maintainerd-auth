# QA report

Generated 2026-12-23T07:44:36.617Z by `npm run qa:report` (web/e2e). Run status: **passed**.

Outcomes: ✅ pass, ❌ known bug (fails on a filed ticket, `knownBug()`), 💥 unexpected failure, ⚠️ flaky (passed on retry), ❓ a known-bug case that now passes (update the ticket), ⏭️ skipped.

| Area | Cases | ✅ Pass | ❌ Known bug | 💥 Fail | ⚠️ Flaky | ❓ Fixed? | ⏭️ Skipped |
|---|---|---|---|---|---|---|---|
| console/messaging | 42 | 32 | 10 | 0 | 0 | 0 | 0 |
| console/security | 138 | 109 | 29 | 0 | 0 | 0 | 0 |
| console/templates | 80 | 66 | 14 | 0 | 0 | 0 | 0 |
| console/webhooks | 70 | 57 | 13 | 0 | 0 | 0 | 0 |
| **Total** | 330 | 264 | 66 | 0 | 0 | 0 | 0 |

## Tickets filed from these cases

- [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) — server length limits count bytes, not characters
- [PLT-046](../../../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) — template content is not validated on save: whitespace-only subjects, unparsable bodies and unbounded SMS messages are stored
- [PLT-047](../../../planning/backlog/07-platform-infra/PLT-047-messaging-config-apis-store-values-the-forms-refuse.md) — the email and SMS config APIs store values the forms refuse or the server should clean: a padded host, a javascript: logo URL, a negative daily limit, a malformed From Number
- [PLT-048](../../../planning/backlog/07-platform-infra/PLT-048-webhook-create-mishandles-values-at-its-limits.md) — webhook create mishandles values at its limits: max_retries 0 is stored as 3, timeout_seconds 0 is accepted, and a URL over the column width is a 500
- [PLT-049](../../../planning/backlog/07-platform-infra/PLT-049-webhook-secret-rotation-returns-no-new-secret.md) — PUT with rotate_secret answers without a signing_secret, so the console has no new secret to show
- [PLT-050](../../../planning/backlog/07-platform-infra/PLT-050-ip-rules-list-answers-500-when-filtered-by-address.md) — the IP rules list answers 500 when it is filtered by ip_address, so the search box of the tab never returns rows
- [PLT-051](../../../planning/backlog/07-platform-infra/PLT-051-token-settings-cannot-be-saved-with-no-additional-claims.md) — the Token settings cannot be saved with no additional claims: an empty list is dropped by the update and the server answers "config cannot be empty"
- [PLT-052](../../../planning/backlog/07-platform-infra/PLT-052-security-settings-without-a-maximum-accept-any-number.md) — security settings without a maximum accept any number, however large (2147483648 hours of lockout reset, 2147483648 sessions)
- [UIX-284](../../../planning/backlog/14-frontend/UIX-284-template-forms-accept-blank-content-and-an-unbounded-subject.md) — the template forms accept whitespace-only content and the email subject has no maximum
- [UIX-285](../../../planning/backlog/14-frontend/UIX-285-saving-a-template-toasts-success-twice.md) — saving a template shows the success toast twice
- [UIX-286](../../../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) — the messaging configure forms show no error summary and show a server refusal only as a toast
- [UIX-287](../../../planning/backlog/14-frontend/UIX-287-webhook-form-accepts-http-urls.md) — the webhook form accepts http:// and private addresses; the server refuses them, so the person learns only after a round trip
- [UIX-288](../../../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) — the security forms do not check the cross-field and upper-limit rules the server enforces; the person learns only after a round trip
- [UIX-289](../../../planning/backlog/14-frontend/UIX-289-edit-form-reopened-by-back-after-a-save-is-dirty.md) — the edit form reopened by the browser Back after a save is dirty: Cancel asks to discard changes that were never made
- [UIX-290](../../../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) — menus and headers offer actions the signed-in role cannot perform (templates, webhooks, security rules, messaging)
- [UIX-291](../../../planning/backlog/14-frontend/UIX-291-more-controls-send-a-second-request-on-a-double-click.md) — the IP rule dialog and the webhook event switches send a second request on a double click (same class as UIX-219/226, outside the dialogs they fixed)
- [UIX-292](../../../planning/backlog/14-frontend/UIX-292-replay-on-one-endpoint-replays-to-every-active-endpoint.md) — Replay on one endpoint's deliveries tab posts only the event id, so the server replays it to every active endpoint of the tenant
- [UIX-293](../../../planning/backlog/14-frontend/UIX-293-webhook-events-tab-fails-colour-contrast.md) — the event rows on the webhook Events tab fail colour contrast (axe color-contrast, serious, 90 nodes)
- [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) — the security forms coerce or ignore number input: a cleared or below-minimum value becomes 0 or 1 and is saved, and an error does not clear when the value is fixed

## console/messaging

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-MSG-01 | email delivery form › C-MSG-01 A happy path: every field saved as entered, shown on the delivery tab, returned by the API | ✅ |  |
| C-MSG-02 | email delivery form › C-MSG-02 A the password is write-only: never in the API, the delivery tab or the form after saving; blank keeps it and is not sent | ✅ |  |
| C-MSG-03 | email delivery form › C-MSG-03 A the Show password toggle reveals only what was typed in this session | ✅ |  |
| C-MSG-04 | email delivery form › C-MSG-04 A the empty state offers Configure; the delivery tab and /email-config/status agree after a save | ✅ |  |
| C-MSG-05 | email delivery form › C-MSG-05 B an empty From Address: its own message, the summary counts it, aria-invalid, no PUT | ❌ | [UIX-286](../../../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-06 | email delivery form › C-MSG-06 C format rules: addresses, port and logo URL each show their message, no PUT | ✅ |  |
| C-MSG-07 | email delivery form › C-MSG-07 C a logo URL that is not http(s) is refused by the form (javascript:, data:, a bare host) | ✅ |  |
| C-MSG-08 | email delivery form › C-MSG-08 D port 0, 1, 65535 and 65536: the bounds the form and the server agree on | ✅ |  |
| C-MSG-09 | email delivery form › C-MSG-09 D the server refuses out-of-range and malformed values the same way (crafted requests) | ✅ |  |
| C-MSG-10 | email delivery form › C-MSG-10 D a 255-character host, user name and sender name are saved | ✅ |  |
| C-MSG-11 | email delivery form › C-MSG-11 D a 256-character host, user name or sender name is refused on the field before any request | ❌ | [UIX-286](../../../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-12 | email delivery form › C-MSG-12 D leading and trailing spaces in the host and addresses are not stored | ❌ | [PLT-047](../../../planning/backlog/07-platform-infra/PLT-047-messaging-config-apis-store-values-the-forms-refuse.md) |
| C-MSG-13 | email delivery form › C-MSG-13 F double click Save Changes sends exactly one PUT | ✅ |  |
| C-MSG-14 | email delivery form › C-MSG-14 G a 500 on save: the message is shown, the form keeps its values and is usable, nothing claims success | ✅ |  |
| C-MSG-15 | email delivery form › C-MSG-15 G a real 400 from the server (a field the form lets through): its reason is shown on the form | ❌ | [UIX-286](../../../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-16 | email delivery form › C-MSG-16 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | ✅ |  |
| C-MSG-17 | email delivery form › C-MSG-17 K keyboard only: Tab through the fields in order, change the encryption with the keys, Enter saves | ✅ |  |
| C-MSG-18 | email delivery form › C-MSG-18 K and L axe and raw-key scan: the delivery tab, the form, the form with every error, the discard dialog | ✅ |  |
| C-MSG-19 | email delivery form › C-MSG-19 D a sender name of 200 accented letters (400 bytes, 200 characters) is saved as typed | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-MSG-31 | SMS delivery form › C-MSG-31 A happy path (Twilio): every field saved as entered, shown on the delivery tab, returned by the API | ✅ |  |
| C-MSG-32 | SMS delivery form › C-MSG-32 A the From Number is stored in E.164 whatever way it is typed | ✅ |  |
| C-MSG-33 | SMS delivery form › C-MSG-33 A each provider shows its own credential labels and only the sender fields it uses; Log (testing) takes no credentials | ✅ |  |
| C-MSG-34 | SMS delivery form › C-MSG-34 A the auth token is write-only: never in the API, the delivery tab or the form after saving; blank keeps it and is not sent | ✅ |  |
| C-MSG-35 | SMS delivery form › C-MSG-35 B switching provider needs the new provider's secret: its own message on the field, no PUT | ✅ |  |
| C-MSG-36 | SMS delivery form › C-MSG-36 B the form shows an error summary that counts the invalid fields | ❌ | [UIX-286](../../../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-37 | SMS delivery form › C-MSG-37 C format rules: a From Number that is not a phone number, a negative daily limit | ✅ |  |
| C-MSG-38 | SMS delivery form › C-MSG-38 D Account SID 255/256, Sender ID 50/51 (Vonage), daily limit 0 and -1 | ✅ |  |
| C-MSG-39 | SMS delivery form › C-MSG-39 D the server refuses what it can check: unknown provider, SID or number past the limits | ✅ |  |
| C-MSG-40 | SMS delivery form › C-MSG-40 D the server refuses a negative daily send limit, a From Number that is not a phone number and a provider switch without the new secret | ❌ | [PLT-047](../../../planning/backlog/07-platform-infra/PLT-047-messaging-config-apis-store-values-the-forms-refuse.md) |
| C-MSG-41 | SMS delivery form › C-MSG-41 F double click Save Changes sends exactly one PUT | ✅ |  |
| C-MSG-42 | SMS delivery form › C-MSG-42 G a 500 on save: the message is shown, the form keeps its values and is usable, nothing claims success | ✅ |  |
| C-MSG-43 | SMS delivery form › C-MSG-43 G a real 400 from the server: its reason is shown on the form | ❌ | [UIX-286](../../../planning/backlog/14-frontend/UIX-286-messaging-forms-show-no-error-summary-and-server-refusals-only-as-a-toast.md) |
| C-MSG-44 | SMS delivery form › C-MSG-44 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | ✅ |  |
| C-MSG-45 | SMS delivery form › C-MSG-45 K keyboard only: the provider select opens, moves and chooses with the keys and keeps focus; Enter saves | ✅ |  |
| C-MSG-46 | SMS delivery form › C-MSG-46 K and L axe and raw-key scan: the delivery tab (empty and configured), the form, the form with errors, the discard dialog | ✅ |  |
| C-MSG-47 | SMS delivery form › C-MSG-47 D a Sender ID of 40 accented letters (80 bytes, 40 characters) is saved as typed; the limit is 50 characters | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-MSG-100 | messaging: permission denied for a lesser role › C-MSG-100 H an admin with only the read permissions sees both tabs, no Configure button; the configure routes are refused | ❌ | [UIX-290](../../../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-MSG-101 | messaging: permission denied for a lesser role › C-MSG-101 H the same admin's browser reads the configs (200) and is answered 403 to a save; nothing changes | ✅ |  |
| C-MSG-102 | messaging: permission denied for a lesser role › C-MSG-102 H an admin with no messaging permission gets "You don't have access" on /messaging and 403 from the API | ✅ |  |
| C-MSG-105 | messaging tabs › C-MSG-105 J the selected tab is part of the URL and survives a reload | ✅ |  |
| C-MSG-106 | messaging tabs › C-MSG-106 K keyboard only: the arrow keys move between the tabs, Tab reaches Configure, Enter opens the form | ✅ |  |
| C-MSG-107 | messaging tabs › C-MSG-107 K and L axe and raw-key scan of the page with each tab open | ✅ |  |

## console/security

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-SEC-20 | Password Policy configure page › C-SEC-20 D a value that cannot be stored (2147483648) is refused on Temporary Password Validity (hours) | ✅ |  |
| C-SEC-21 | Password Policy configure page › C-SEC-21 A happy path: change Temporary Password Validity (hours), saved, shown on the view tab, nothing else changes | ✅ |  |
| C-SEC-22 | Password Policy configure page › C-SEC-22 B a cleared number field is refused with its own message: summary, aria-invalid, no PUT | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-23 | Password Policy configure page › C-SEC-23 C D every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-24 | Password Policy configure page › C-SEC-24 F double click Save Changes sends exactly one PUT | ✅ |  |
| C-SEC-25 | Password Policy configure page › C-SEC-25 G a 500 on save: the message is shown, the form keeps the edit and is usable, nothing claims success | ✅ |  |
| C-SEC-26 | Password Policy configure page › C-SEC-26 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | ✅ |  |
| C-SEC-27 | Password Policy configure page › C-SEC-27 K keyboard only: reach the field with Tab, type, Enter saves | ✅ |  |
| C-SEC-28 | Password Policy configure page › C-SEC-28 K and L axe and raw-key scan: the view tab, the form, the form after a refusal, the discard dialog | ✅ |  |
| C-SEC-29 | Password Policy configure page › C-SEC-29 D the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | ✅ |  |
| C-SEC-30 | Multi-Factor Auth configure page › C-SEC-30 D a value that cannot be stored (2147483648) is refused on Trusted Device (days) | ✅ |  |
| C-SEC-31 | Multi-Factor Auth configure page › C-SEC-31 A happy path: change Trusted Device (days), saved, shown on the view tab, nothing else changes | ✅ |  |
| C-SEC-32 | Multi-Factor Auth configure page › C-SEC-32 B a cleared number field is refused with its own message: summary, aria-invalid, no PUT | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-33 | Multi-Factor Auth configure page › C-SEC-33 C D every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-34 | Multi-Factor Auth configure page › C-SEC-34 F double click Save Changes sends exactly one PUT | ✅ |  |
| C-SEC-35 | Multi-Factor Auth configure page › C-SEC-35 G a 500 on save: the message is shown, the form keeps the edit and is usable, nothing claims success | ✅ |  |
| C-SEC-36 | Multi-Factor Auth configure page › C-SEC-36 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | ✅ |  |
| C-SEC-37 | Multi-Factor Auth configure page › C-SEC-37 K keyboard only: reach the field with Tab, type, Enter saves | ✅ |  |
| C-SEC-38 | Multi-Factor Auth configure page › C-SEC-38 K and L axe and raw-key scan: the view tab, the form, the form after a refusal, the discard dialog | ✅ |  |
| C-SEC-39 | Multi-Factor Auth configure page › C-SEC-39 D the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | ✅ |  |
| C-SEC-40 | Account Lockout configure page › C-SEC-40 D a value that cannot be stored (2147483648) is refused on Progression Reset (hours) | ❌ | [PLT-052](../../../planning/backlog/07-platform-infra/PLT-052-security-settings-without-a-maximum-accept-any-number.md) |
| C-SEC-41 | Account Lockout configure page › C-SEC-41 A happy path: change Progression Reset (hours), saved, shown on the view tab, nothing else changes | ✅ |  |
| C-SEC-42 | Account Lockout configure page › C-SEC-42 B a cleared number field is refused with its own message: summary, aria-invalid, no PUT | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-43 | Account Lockout configure page › C-SEC-43 C D every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-44 | Account Lockout configure page › C-SEC-44 F double click Save Changes sends exactly one PUT | ✅ |  |
| C-SEC-45 | Account Lockout configure page › C-SEC-45 G a 500 on save: the message is shown, the form keeps the edit and is usable, nothing claims success | ✅ |  |
| C-SEC-46 | Account Lockout configure page › C-SEC-46 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | ✅ |  |
| C-SEC-47 | Account Lockout configure page › C-SEC-47 K keyboard only: reach the field with Tab, type, Enter saves | ✅ |  |
| C-SEC-48 | Account Lockout configure page › C-SEC-48 K and L axe and raw-key scan: the view tab, the form, the form after a refusal, the discard dialog | ✅ |  |
| C-SEC-49 | Account Lockout configure page › C-SEC-49 D the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | ✅ |  |
| C-SEC-50 | Sessions configure page › C-SEC-50 D a value that cannot be stored (2147483648) is refused on Reuse Grace (seconds) | ❌ | [PLT-052](../../../planning/backlog/07-platform-infra/PLT-052-security-settings-without-a-maximum-accept-any-number.md) |
| C-SEC-51 | Sessions configure page › C-SEC-51 A happy path: change Reuse Grace (seconds), saved, shown on the view tab, nothing else changes | ✅ |  |
| C-SEC-52 | Sessions configure page › C-SEC-52 B a cleared number field is refused with its own message: summary, aria-invalid, no PUT | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-53 | Sessions configure page › C-SEC-53 C D every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-54 | Sessions configure page › C-SEC-54 F double click Save Changes sends exactly one PUT | ✅ |  |
| C-SEC-55 | Sessions configure page › C-SEC-55 G a 500 on save: the message is shown, the form keeps the edit and is usable, nothing claims success | ✅ |  |
| C-SEC-56 | Sessions configure page › C-SEC-56 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | ✅ |  |
| C-SEC-57 | Sessions configure page › C-SEC-57 K keyboard only: reach the field with Tab, type, Enter saves | ✅ |  |
| C-SEC-58 | Sessions configure page › C-SEC-58 K and L axe and raw-key scan: the view tab, the form, the form after a refusal, the discard dialog | ✅ |  |
| C-SEC-59 | Sessions configure page › C-SEC-59 D the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | ✅ |  |
| C-SEC-60 | Tokens configure page › C-SEC-60 D a value that cannot be stored (2147483648) is refused on Clock Skew Leeway (seconds) | ✅ |  |
| C-SEC-61 | Tokens configure page › C-SEC-61 A happy path: change Clock Skew Leeway (seconds), saved, shown on the view tab, nothing else changes | ✅ |  |
| C-SEC-62 | Tokens configure page › C-SEC-62 B a cleared number field is refused with its own message: summary, aria-invalid, no PUT | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-63 | Tokens configure page › C-SEC-63 C D every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | ✅ |  |
| C-SEC-64 | Tokens configure page › C-SEC-64 F double click Save Changes sends exactly one PUT | ✅ |  |
| C-SEC-65 | Tokens configure page › C-SEC-65 G a 500 on save: the message is shown, the form keeps the edit and is usable, nothing claims success | ✅ |  |
| C-SEC-66 | Tokens configure page › C-SEC-66 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | ✅ |  |
| C-SEC-67 | Tokens configure page › C-SEC-67 K keyboard only: reach the field with Tab, type, Enter saves | ✅ |  |
| C-SEC-68 | Tokens configure page › C-SEC-68 K and L axe and raw-key scan: the view tab, the form, the form after a refusal, the discard dialog | ✅ |  |
| C-SEC-69 | Tokens configure page › C-SEC-69 D the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | ✅ |  |
| C-SEC-70 | Registration configure page › C-SEC-70 D a value that cannot be stored (2147483648) is refused on Verification Token TTL (hours) | ❌ | [PLT-052](../../../planning/backlog/07-platform-infra/PLT-052-security-settings-without-a-maximum-accept-any-number.md) |
| C-SEC-71 | Registration configure page › C-SEC-71 A happy path: change Verification Token TTL (hours), saved, shown on the view tab, nothing else changes | ✅ |  |
| C-SEC-72 | Registration configure page › C-SEC-72 B a cleared number field is refused with its own message: summary, aria-invalid, no PUT | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-73 | Registration configure page › C-SEC-73 C D every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-74 | Registration configure page › C-SEC-74 F double click Save Changes sends exactly one PUT | ✅ |  |
| C-SEC-75 | Registration configure page › C-SEC-75 G a 500 on save: the message is shown, the form keeps the edit and is usable, nothing claims success | ✅ |  |
| C-SEC-76 | Registration configure page › C-SEC-76 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | ✅ |  |
| C-SEC-77 | Registration configure page › C-SEC-77 K keyboard only: reach the field with Tab, type, Enter saves | ✅ |  |
| C-SEC-78 | Registration configure page › C-SEC-78 K and L axe and raw-key scan: the view tab, the form, the form after a refusal, the discard dialog | ✅ |  |
| C-SEC-79 | Registration configure page › C-SEC-79 D the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | ✅ |  |
| C-SEC-80 | Threat Protection configure page › C-SEC-80 D a value that cannot be stored (2147483648) is refused on Distinct Accounts Limit (accounts/IP/hour) | ❌ | [PLT-052](../../../planning/backlog/07-platform-infra/PLT-052-security-settings-without-a-maximum-accept-any-number.md) |
| C-SEC-81 | Threat Protection configure page › C-SEC-81 A happy path: change Distinct Accounts Limit (accounts/IP/hour), saved, shown on the view tab, nothing else changes | ✅ |  |
| C-SEC-82 | Threat Protection configure page › C-SEC-82 B a cleared number field is refused with its own message: summary, aria-invalid, no PUT | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-83 | Threat Protection configure page › C-SEC-83 C D every number field refuses a value just outside its form limits (message, aria-invalid, no PUT) | ❌ | [UIX-294](../../../planning/backlog/14-frontend/UIX-294-blank-number-fields-on-the-security-forms-are-saved-as-a-number.md) |
| C-SEC-84 | Threat Protection configure page › C-SEC-84 F double click Save Changes sends exactly one PUT | ✅ |  |
| C-SEC-85 | Threat Protection configure page › C-SEC-85 G a 500 on save: the message is shown, the form keeps the edit and is usable, nothing claims success | ✅ |  |
| C-SEC-86 | Threat Protection configure page › C-SEC-86 J reload mid-edit asks first and drops the edit; Back offers Keep editing or Discard; Back after saving sends no second PUT | ✅ |  |
| C-SEC-87 | Threat Protection configure page › C-SEC-87 K keyboard only: reach the field with Tab, type, Enter saves | ✅ |  |
| C-SEC-88 | Threat Protection configure page › C-SEC-88 K and L axe and raw-key scan: the view tab, the form, the form after a refusal, the discard dialog | ✅ |  |
| C-SEC-89 | Threat Protection configure page › C-SEC-89 D the server enforces its limits on every number field (crafted requests), keeps the limits of the fields that are safe to write, and refuses a negative, a fractional and a text value | ✅ |  |
| C-SEC-101 | D the server refuses Trusted Device above 365 days, and the row is unchanged | ✅ |  |
| C-SEC-102 | D the server refuses Enrollment Grace above 90 days, and the row is unchanged | ✅ |  |
| C-SEC-103 | D the server refuses Admin Grace above 90 days, and the row is unchanged | ✅ |  |
| C-SEC-104 | D the server refuses Recovery Codes between 1 and 7, and the row is unchanged | ✅ |  |
| C-SEC-105 | D the server refuses SMS as a method while Allow SMS is off, and the row is unchanged | ✅ |  |
| C-SEC-106 | D the server refuses a preferred method that is not allowed, and the row is unchanged | ✅ |  |
| C-SEC-107 | D the server refuses SameSite None without Secure cookies, and the row is unchanged | ✅ |  |
| C-SEC-108 | D the server refuses Max Lockout Duration shorter than Lockout Duration, and the row is unchanged | ✅ |  |
| C-SEC-109 | D the server refuses Auto-Confirm together with Require Email Verification, and the row is unchanged | ✅ |  |
| C-SEC-110 | D the server refuses a domain in both the allowed and the blocked list, and the row is unchanged | ✅ |  |
| C-SEC-111 | D the server refuses an email domain that is not a domain, and the row is unchanged | ✅ |  |
| C-SEC-112 | D the server refuses Step-Up Threshold above Block Threshold, and the row is unchanged | ✅ |  |
| C-SEC-113 | D the server refuses IP Reputation Check turned on (no provider is configured), and the row is unchanged | ✅ |  |
| C-SEC-114 | D the server refuses Block Tor Exit Nodes turned on (no provider is configured), and the row is unchanged | ✅ |  |
| C-SEC-115 | D the server refuses an unknown token claim, and the row is unchanged | ✅ |  |
| C-SEC-116 | D the server refuses an unknown signing algorithm, and the row is unchanged | ✅ |  |
| C-SEC-117 | D the server refuses Minimum Length above Maximum Length, and the row is unchanged | ✅ |  |
| C-SEC-118 | D the server refuses an unknown hashing algorithm, and the row is unchanged | ✅ |  |
| C-SEC-119 | D the server refuses an unknown mode, and the row is unchanged | ✅ |  |
| C-SEC-130 | a refusal from the server reaches the person › C-SEC-130 G a real 400 (Max Lockout Duration below Lockout Duration): the reason is shown, the form keeps the values and is usable | ✅ |  |
| C-SEC-131 | a refusal from the server reaches the person › C-SEC-131 G the 400 is shown on the field it names, not only as a toast | ✅ |  |
| C-SEC-132 | a refusal from the server reaches the person › C-SEC-132 A a save is a partial patch: a field left out of a PUT keeps its value; a field the setting does not have is refused | ✅ |  |
| C-SEC-133 | a refusal from the server reaches the person › C-SEC-133 A every setting is readable and complete before anything is saved (defaults are served) | ✅ |  |
| C-SEC-151 | C the form refuses Trusted Device above 365 days on the field before any request | ❌ | [UIX-288](../../../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-152 | C the form refuses Enrollment Grace above 90 days on the field before any request | ❌ | [UIX-288](../../../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-153 | C the form refuses Admin Grace above 90 days on the field before any request | ❌ | [UIX-288](../../../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-158 | C the form refuses Max Lockout Duration shorter than Lockout Duration on the field before any request | ❌ | [UIX-288](../../../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-162 | C the form refuses Step-Up Threshold above Block Threshold on the field before any request | ❌ | [UIX-288](../../../planning/backlog/14-frontend/UIX-288-security-forms-miss-the-rules-the-server-enforces.md) |
| C-SEC-167 | C the form refuses Minimum Length above Maximum Length on the field before any request | ✅ |  |
| C-SEC-170 | A a lower Max Failed Attempts locks the account on the hosted login after that many wrong passwords | ✅ |  |
| C-SEC-171 | A Require Number makes the server refuse a password without a digit, and accept one with a digit | ✅ |  |
| C-SEC-172 | A dropping the roles claim in the Token settings removes it from the next access token (tenant_id is always stamped) | ✅ |  |
| C-SEC-173 | A every additional claim can be removed: saving an empty list stores an empty list | ❌ | [PLT-051](../../../planning/backlog/07-platform-infra/PLT-051-token-settings-cannot-be-saved-with-no-additional-claims.md) |
| C-SEC-200 | add IP rule › C-SEC-200 A happy path: a Deny rule from the dialog is listed and returned by the API as entered | ✅ |  |
| C-SEC-201 | add IP rule › C-SEC-201 A addresses of every shape are accepted and returned: IPv4, IPv4 CIDR, IPv6, IPv6 CIDR | ✅ |  |
| C-SEC-202 | add IP rule › C-SEC-202 B an empty dialog: IP address and Description are required; no POST | ✅ |  |
| C-SEC-203 | add IP rule › C-SEC-203 C addresses that are not IPs or CIDR ranges are refused with the format message; valid shapes are not | ✅ |  |
| C-SEC-204 | add IP rule › C-SEC-204 D a description of 255 characters is saved as typed | ✅ |  |
| C-SEC-205 | add IP rule › C-SEC-205 D the server refuses an over-long description and a whitespace-only one (crafted requests) | ❌ | [PLT-046](../../../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-SEC-206 | add IP rule › C-SEC-206 E there is no uniqueness rule: a second rule for the same address is created by the form and by the API alike | ✅ |  |
| C-SEC-207 | add IP rule › C-SEC-207 F double click Add Rule sends exactly one POST; one rule exists | ❌ | [UIX-291](../../../planning/backlog/14-frontend/UIX-291-more-controls-send-a-second-request-on-a-double-click.md) |
| C-SEC-208 | add IP rule › C-SEC-208 G a 500 on create: the message is shown, the dialog stays open with its values, nothing claims success | ✅ |  |
| C-SEC-209 | add IP rule › C-SEC-209 J Cancel and Escape close the dialog without a request; reopening it is empty | ✅ |  |
| C-SEC-210 | add IP rule › C-SEC-210 K keyboard only: open the dialog with Enter, fill, choose the type with the keys, Enter submits; focus returns to the opener | ✅ |  |
| C-SEC-211 | add IP rule › C-SEC-211 K and L axe and raw-key scan: the empty tab, the list, the add dialog with errors | ✅ |  |
| C-SEC-212 | add IP rule › C-SEC-212 D a description of 200 accented letters (400 bytes, 200 characters) is saved as typed | ✅ |  |
| C-SEC-220 | IP rule actions › C-SEC-220 A Edit Rule: change the address, description and status; saved as entered | ✅ |  |
| C-SEC-221 | IP rule actions › C-SEC-221 A Deactivate Rule explains it is no longer enforced, then Activate Rule enforces it again | ✅ |  |
| C-SEC-222 | IP rule actions › C-SEC-222 A a Deny rule is enforced on the sign-in route: requests from its range are refused; deactivating the rule lifts the refusal | ✅ |  |
| C-SEC-223 | IP rule actions › C-SEC-223 A Delete Rule: the button waits for the exact address; the rule is gone | ✅ |  |
| C-SEC-224 | IP rule actions › C-SEC-224 F double click the Deactivate confirm and the Delete confirm send one request each | ✅ |  |
| C-SEC-225 | IP rule actions › C-SEC-225 F double click Update sends exactly one PUT | ❌ | [UIX-291](../../../planning/backlog/14-frontend/UIX-291-more-controls-send-a-second-request-on-a-double-click.md) |
| C-SEC-226 | IP rule actions › C-SEC-226 G a 500 on the status change and on delete: shown, no success toast, the rule is kept | ✅ |  |
| C-SEC-227 | IP rule actions › C-SEC-227 J Cancel on a confirm dialog sends nothing; K and L axe and raw-key scan of the confirm and delete dialogs | ✅ |  |
| C-SEC-228 | IP rule actions › C-SEC-228 A the search box finds a rule by its address and by its description, the status filter narrows the list, and both survive a reload | ❌ | [PLT-050](../../../planning/backlog/07-platform-infra/PLT-050-ip-rules-list-answers-500-when-filtered-by-address.md) |
| C-SEC-229 | IP rule actions › C-SEC-229 I an id that belongs to no tenant answers 404 on read, update, status and delete | ✅ |  |
| C-SEC-230 | IP rule actions › C-SEC-230 A the status filter of the rules tab narrows the list and survives a reload | ✅ |  |
| C-SEC-300 | security tabs › C-SEC-300 J the selected tab is part of the URL and survives a reload; the default is Password Policy; an unknown tab falls back | ✅ |  |
| C-SEC-301 | security tabs › C-SEC-301 A every view tab shows the stored values: what the API holds is what the tab says | ✅ |  |
| C-SEC-302 | security tabs › C-SEC-302 K keyboard only: the arrow keys move between the tabs, Tab reaches Configure, Enter opens the form | ✅ |  |
| C-SEC-303 | security tabs › C-SEC-303 A Configure on each tab opens its own form | ✅ |  |
| C-SEC-304 | security tabs › C-SEC-304 A the Signing Keys tab lists the active key; Mark compromised asks first and Cancel sends nothing | ✅ |  |
| C-SEC-305 | security tabs › C-SEC-305 K and L axe and raw-key scan of the Signing Keys tab | ✅ |  |
| C-SEC-310 | security: permission denied for a lesser role › C-SEC-310 H a security-setting:read-only admin sees every settings tab but no Configure button; the configure routes are refused | ❌ | [UIX-290](../../../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-SEC-311 | security: permission denied for a lesser role › C-SEC-311 H the same admin's browser reads every setting and is answered 403 to every save; nothing changes | ✅ |  |
| C-SEC-312 | security: permission denied for a lesser role › C-SEC-312 H an admin with no security permission gets "You don't have access" on /security and 403 from every setting | ✅ |  |
| C-SEC-313 | security: permission denied for a lesser role › C-SEC-313 H an ip-restriction-rule:read-only admin sees the rules but no Add IP Rule or row actions; the browser is answered 403 to create, update, status and delete | ❌ | [UIX-290](../../../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-SEC-314 | security: permission denied for a lesser role › C-SEC-314 H a lesser admin cannot rotate, retire or compromise a signing key | ✅ |  |

## console/templates

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-TPL-01 | Email Template form › C-TPL-01 A happy path: every field saved as entered, the list shows the status | ✅ |  |
| C-TPL-02 | Email Template form › C-TPL-02 A the name is read-only and the edit keeps what was not touched | ✅ |  |
| C-TPL-03 | email template subject › C-TPL-03 D a subject of 255 characters is saved (the server limit) | ✅ |  |
| C-TPL-04 | email template subject › C-TPL-04 D 255 emoji (four bytes each) are 255 characters: saved; 256 refused by the server with its own message | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-TPL-05 | Email Template form › C-TPL-05 B required fields empty: one error each, summary, aria-invalid, no PUT | ✅ |  |
| C-TPL-06 | Email Template form › C-TPL-06 C the short field needs 3 characters; 2 is refused, 3 is accepted | ✅ |  |
| C-TPL-07 | Email Template form › C-TPL-07 D unicode and emoji are saved as typed (counted in characters, not bytes) | ✅ |  |
| C-TPL-08 | Email Template form › C-TPL-08 D a whitespace-only body is refused on the form, nothing is sent | ❌ | [UIX-284](../../../planning/backlog/14-frontend/UIX-284-template-forms-accept-blank-content-and-an-unbounded-subject.md) |
| C-TPL-09 | Email Template form › C-TPL-09 D the server saves a very large body and returns it unchanged | ✅ |  |
| C-TPL-10 | Email Template form › C-TPL-10 A one success toast per save (the hook and the page both announce it) | ❌ | [UIX-285](../../../planning/backlog/14-frontend/UIX-285-saving-a-template-toasts-success-twice.md) |
| C-TPL-12 | Email Template form › C-TPL-12 F double click Update Template sends exactly one PUT | ✅ |  |
| C-TPL-13 | Email Template form › C-TPL-13 G a 500 on save: the error is shown, the form keeps the edit and is usable again | ✅ |  |
| C-TPL-14 | Email Template form › C-TPL-14 G a real 400 from the server: its reason is shown, the form keeps the edit, nothing is saved | ✅ |  |
| C-TPL-15 | Email Template form › C-TPL-15 G an unknown template id shows the not-found state, no crash, no raw keys | ✅ |  |
| C-TPL-16 | Email Template form › C-TPL-16 J reload mid-edit asks first and drops the edit; Back asks Keep editing or Discard | ✅ |  |
| C-TPL-17 | Email Template form › C-TPL-17 J after saving, browser Back sends no second PUT and a clean Cancel leaves without a prompt | ❌ | [UIX-289](../../../planning/backlog/14-frontend/UIX-289-edit-form-reopened-by-back-after-a-save-is-dirty.md) |
| C-TPL-18 | Email Template form › C-TPL-18 K keyboard only: Tab through the fields, change one, Enter on Update Template | ✅ |  |
| C-TPL-19 | Email Template form › C-TPL-19 K keyboard only: the status select opens, moves and chooses with the keys and keeps focus | ✅ |  |
| C-TPL-20 | Email Template form › C-TPL-20 K and L axe scan and raw-key scan: the form, with every error shown, and the discard dialog | ✅ |  |
| C-TPL-21 | email template subject › C-TPL-21 D a subject of 256 characters is refused on the field before any request | ❌ | [UIX-284](../../../planning/backlog/14-frontend/UIX-284-template-forms-accept-blank-content-and-an-unbounded-subject.md) |
| C-TPL-22 | email template subject › C-TPL-22 C the server refuses a body that is not a valid template (an unclosed action would break every send) | ❌ | [PLT-046](../../../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-TPL-23 | email template subject › C-TPL-23 D a whitespace-only subject is refused (it would send mail with a blank subject line) | ❌ | [PLT-046](../../../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-TPL-31 | SMS Template form › C-TPL-31 A happy path: every field saved as entered, the list shows the status | ✅ |  |
| C-TPL-32 | SMS Template form › C-TPL-32 A the name is read-only and the edit keeps what was not touched | ✅ |  |
| C-TPL-35 | SMS Template form › C-TPL-35 B required fields empty: one error each, summary, aria-invalid, no PUT | ✅ |  |
| C-TPL-36 | SMS Template form › C-TPL-36 C the short field needs 3 characters; 2 is refused, 3 is accepted | ✅ |  |
| C-TPL-37 | SMS Template form › C-TPL-37 D unicode and emoji are saved as typed (counted in characters, not bytes) | ✅ |  |
| C-TPL-38 | SMS Template form › C-TPL-38 D a whitespace-only body is refused on the form, nothing is sent | ❌ | [UIX-284](../../../planning/backlog/14-frontend/UIX-284-template-forms-accept-blank-content-and-an-unbounded-subject.md) |
| C-TPL-39 | SMS Template form › C-TPL-39 D the server saves a very large body and returns it unchanged | ✅ |  |
| C-TPL-40 | SMS Template form › C-TPL-40 A one success toast per save (the hook and the page both announce it) | ❌ | [UIX-285](../../../planning/backlog/14-frontend/UIX-285-saving-a-template-toasts-success-twice.md) |
| C-TPL-42 | SMS Template form › C-TPL-42 F double click Update Template sends exactly one PUT | ✅ |  |
| C-TPL-43 | SMS Template form › C-TPL-43 G a 500 on save: the error is shown, the form keeps the edit and is usable again | ✅ |  |
| C-TPL-44 | SMS Template form › C-TPL-44 G a real 400 from the server: its reason is shown, the form keeps the edit, nothing is saved | ✅ |  |
| C-TPL-45 | SMS Template form › C-TPL-45 G an unknown template id shows the not-found state, no crash, no raw keys | ✅ |  |
| C-TPL-46 | SMS Template form › C-TPL-46 J reload mid-edit asks first and drops the edit; Back asks Keep editing or Discard | ✅ |  |
| C-TPL-47 | SMS Template form › C-TPL-47 J after saving, browser Back sends no second PUT and a clean Cancel leaves without a prompt | ❌ | [UIX-289](../../../planning/backlog/14-frontend/UIX-289-edit-form-reopened-by-back-after-a-save-is-dirty.md) |
| C-TPL-48 | SMS Template form › C-TPL-48 K keyboard only: Tab through the fields, change one, Enter on Update Template | ✅ |  |
| C-TPL-49 | SMS Template form › C-TPL-49 K keyboard only: the status select opens, moves and chooses with the keys and keeps focus | ✅ |  |
| C-TPL-50 | SMS Template form › C-TPL-50 K and L axe scan and raw-key scan: the form, with every error shown, and the discard dialog | ✅ |  |
| C-TPL-51 | SMS template message › C-TPL-51 C the server refuses a message that is not a valid template ({{.OTP is stored today) | ❌ | [PLT-046](../../../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-TPL-52 | SMS template message › C-TPL-52 D the message field counts characters, not bytes, and the server keeps them all | ✅ |  |
| C-TPL-53 | SMS template message › C-TPL-53 D the server bounds an SMS message (a text over the carrier limit is refused, not stored) | ❌ | [PLT-046](../../../planning/backlog/07-platform-infra/PLT-046-template-content-is-stored-without-any-check.md) |
| C-TPL-61 | Email Template status › C-TPL-61 A row menu: Deactivate explains the effect, confirms, saves; then the header Activate restores it | ✅ |  |
| C-TPL-62 | Email Template status › C-TPL-62 A the row menu offers only the valid transition for each status | ✅ |  |
| C-TPL-63 | Email Template status › C-TPL-63 F double click the Deactivate confirm sends exactly one PATCH | ✅ |  |
| C-TPL-64 | Email Template status › C-TPL-64 J Cancel and Escape on the confirm dialog send nothing | ✅ |  |
| C-TPL-65 | Email Template status › C-TPL-65 G a 500 on the status change: the error is shown, no success toast, the badge is unchanged | ✅ |  |
| C-TPL-66 | Email Template status › C-TPL-66 K keyboard only: row menu, Deactivate Template, Enter on the confirm | ✅ |  |
| C-TPL-67 | Email Template status › C-TPL-67 K and L axe and raw-key scan of the confirm dialog and the toast | ✅ |  |
| C-TPL-68 | Email Template status › C-TPL-68 H the status API refuses an unknown status | ✅ |  |
| C-TPL-81 | SMS Template status › C-TPL-81 A row menu: Deactivate explains the effect, confirms, saves; then the header Activate restores it | ✅ |  |
| C-TPL-82 | SMS Template status › C-TPL-82 A the row menu offers only the valid transition for each status | ✅ |  |
| C-TPL-83 | SMS Template status › C-TPL-83 F double click the Deactivate confirm sends exactly one PATCH | ✅ |  |
| C-TPL-84 | SMS Template status › C-TPL-84 J Cancel and Escape on the confirm dialog send nothing | ✅ |  |
| C-TPL-85 | SMS Template status › C-TPL-85 G a 500 on the status change: the error is shown, no success toast, the badge is unchanged | ✅ |  |
| C-TPL-86 | SMS Template status › C-TPL-86 K keyboard only: row menu, Deactivate Template, Enter on the confirm | ✅ |  |
| C-TPL-87 | SMS Template status › C-TPL-87 K and L axe and raw-key scan of the confirm dialog and the toast | ✅ |  |
| C-TPL-88 | SMS Template status › C-TPL-88 H the status API refuses an unknown status | ✅ |  |
| C-TPL-101 | Email Template listing and details › C-TPL-101 A search finds a template by name and by subject; a miss shows the empty state | ✅ |  |
| C-TPL-102 | Email Template listing and details › C-TPL-102 A the status filter narrows the list and survives a reload | ✅ |  |
| C-TPL-103 | Email Template listing and details › C-TPL-103 J a row opens the details page; browser Back returns to the same searched list | ✅ |  |
| C-TPL-104 | Email Template listing and details › C-TPL-104 A the details page shows what was saved and the Preview tab renders the HTML | ✅ |  |
| C-TPL-105 | Email Template listing and details › C-TPL-105 A View Details and Edit Template from the row menu, and Edit from the header, reach the right pages | ✅ |  |
| C-TPL-106 | Email Template listing and details › C-TPL-106 K keyboard only: Tab from search reaches the row menu; Enter opens it | ✅ |  |
| C-TPL-107 | Email Template listing and details › C-TPL-107 K and L axe and raw-key scan: the listing, the row menu, the details page with both tabs, the header menu | ✅ |  |
| C-TPL-108 | Email Template listing and details › C-TPL-108 I an id that belongs to no tenant answers 404 on read, update and status, and the pages show not found | ✅ |  |
| C-TPL-120 | Email Template: permission denied for a lesser role › C-TPL-120 H a email-template:read-only admin sees the list and details but no Edit or status action; /edit is refused | ❌ | [UIX-290](../../../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-TPL-121 | Email Template: permission denied for a lesser role › C-TPL-121 H the same admin's browser is answered 403 to a save and a status change; nothing changes | ✅ |  |
| C-TPL-122 | Email Template: permission denied for a lesser role › C-TPL-122 H a user with no template permission cannot read the list or a template | ✅ |  |
| C-TPL-131 | SMS Template listing and details › C-TPL-131 A search finds a template by name; a miss shows the empty state | ✅ |  |
| C-TPL-132 | SMS Template listing and details › C-TPL-132 A the status filter narrows the list and survives a reload | ✅ |  |
| C-TPL-133 | SMS Template listing and details › C-TPL-133 J a row opens the details page; browser Back returns to the same searched list | ✅ |  |
| C-TPL-134 | SMS Template listing and details › C-TPL-134 A the details page shows what was saved and counts the characters | ✅ |  |
| C-TPL-135 | SMS Template listing and details › C-TPL-135 A View Details and Edit Template from the row menu, and Edit from the header, reach the right pages | ✅ |  |
| C-TPL-136 | SMS Template listing and details › C-TPL-136 K keyboard only: Tab from search reaches the row menu; Enter opens it | ✅ |  |
| C-TPL-137 | SMS Template listing and details › C-TPL-137 K and L axe and raw-key scan: the listing, the row menu, the details page, the header menu | ✅ |  |
| C-TPL-138 | SMS Template listing and details › C-TPL-138 I an id that belongs to no tenant answers 404 on read, update and status, and the pages show not found | ✅ |  |
| C-TPL-150 | SMS Template: permission denied for a lesser role › C-TPL-150 H a sms-template:read-only admin sees the list and details but no Edit or status action; /edit is refused | ❌ | [UIX-290](../../../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-TPL-151 | SMS Template: permission denied for a lesser role › C-TPL-151 H the same admin's browser is answered 403 to a save and a status change; nothing changes | ✅ |  |
| C-TPL-152 | SMS Template: permission denied for a lesser role › C-TPL-152 H a user with no template permission cannot read the list or a template | ✅ |  |

## console/webhooks

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| C-WHK-01 | create webhook › C-WHK-01 A happy path: every field saved as entered; the one-time secret page; the API returns the endpoint | ✅ |  |
| C-WHK-02 | create webhook › C-WHK-02 A the signing secret is shown once: not in the API, the details page, the list or the page after leaving | ✅ |  |
| C-WHK-03 | create webhook › C-WHK-03 A the secret page copies the secret to the clipboard and says so | ✅ |  |
| C-WHK-04 | create webhook › C-WHK-04 B required fields empty: one message each, the summary counts them, aria-invalid, no POST | ✅ |  |
| C-WHK-05 | create webhook › C-WHK-05 C format rules: not a URL, retries and timeout out of range or fractional, description too long; no POST | ✅ |  |
| C-WHK-06 | create webhook › C-WHK-06 C a plain http:// URL is refused by the form before any request (the server only accepts https) | ❌ | [UIX-287](../../../planning/backlog/14-frontend/UIX-287-webhook-form-accepts-http-urls.md) |
| C-WHK-07 | create webhook › C-WHK-07 C the server refuses http:// and internal addresses: its reason is shown on the URL field, nothing is created | ✅ |  |
| C-WHK-08 | create webhook › C-WHK-08 D retries 10 and timeout 120 (the upper limits) are accepted by the form and saved by the server | ✅ |  |
| C-WHK-09 | create webhook › C-WHK-09 D the server enforces the same limits as the form (crafted requests) | ❌ | [PLT-048](../../../planning/backlog/07-platform-infra/PLT-048-webhook-create-mishandles-values-at-its-limits.md) |
| C-WHK-10 | create webhook › C-WHK-10 D a URL of 2048 characters is saved; 2049 is refused by the form | ✅ |  |
| C-WHK-11 | create webhook › C-WHK-11 D a description of 500 characters is saved; 501 is refused | ✅ |  |
| C-WHK-12 | create webhook › C-WHK-12 D 400 emoji are 400 characters: the form accepts them (it counts UTF-16 units, so it refuses past 250) | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-WHK-13 | create webhook › C-WHK-13 D leading and trailing spaces around the URL are not stored | ✅ |  |
| C-WHK-14 | create webhook › C-WHK-14 E two endpoints may share a URL when the server accepts it; the answer is the same on the form and the API | ✅ |  |
| C-WHK-15 | create webhook › C-WHK-15 F double click Create Webhook sends exactly one POST; one endpoint exists | ✅ |  |
| C-WHK-16 | create webhook › C-WHK-16 G a 500 on create: the message is shown, the form keeps its values and is usable, no secret page | ✅ |  |
| C-WHK-17 | create webhook › C-WHK-17 J reload mid-form asks first, nothing is created; Cancel and Back ask Keep editing or Discard; Back after the secret page sends no POST | ✅ |  |
| C-WHK-18 | create webhook › C-WHK-18 K keyboard only: fill the form with the keys, Enter submits, Tab to the continue button, Enter opens the details | ✅ |  |
| C-WHK-19 | create webhook › C-WHK-19 K and L axe and raw-key scan: the empty form, with every error, and the secret page | ✅ |  |
| C-WHK-20 | create webhook › C-WHK-20 D Max retries 0 (never retry) is saved as 0, and a timeout of 1 second as 1 | ❌ | [PLT-048](../../../planning/backlog/07-platform-infra/PLT-048-webhook-create-mishandles-values-at-its-limits.md) |
| C-WHK-21 | create webhook › C-WHK-21 D a description of 500 Japanese characters (1500 bytes) is saved as typed | ❌ | [IAM-040](../../../planning/backlog/05-iam-pdp-grpc-federation/IAM-040-server-length-limits-count-bytes-not-characters.md) |
| C-WHK-22 | create webhook › C-WHK-22 D the server refuses a URL longer than the form allows (2049 characters) with a 400 | ❌ | [PLT-048](../../../planning/backlog/07-platform-infra/PLT-048-webhook-create-mishandles-values-at-its-limits.md) |
| C-WHK-30 | edit webhook › C-WHK-30 A happy path: change every field; no secret page without a rotation; the API shows the edit | ✅ |  |
| C-WHK-31 | edit webhook › C-WHK-31 A Rotate signing secret: a new secret is shown once and the old one is not returned again | ❌ | [PLT-049](../../../planning/backlog/07-platform-infra/PLT-049-webhook-secret-rotation-returns-no-new-secret.md) |
| C-WHK-32 | edit webhook › C-WHK-32 B edit: empty URL, retries and timeout show their messages; no PUT | ✅ |  |
| C-WHK-33 | edit webhook › C-WHK-33 C D edit: 11 retries, 121 seconds and a 501-character description are refused; boundary values are saved | ✅ |  |
| C-WHK-34 | edit webhook › C-WHK-34 E editing onto another endpoint's URL gives the same answer as creating one | ✅ |  |
| C-WHK-35 | edit webhook › C-WHK-35 F double click Update Webhook sends exactly one PUT | ✅ |  |
| C-WHK-36 | edit webhook › C-WHK-36 F double click Update with Rotate signing secret rotates once: one PUT, one secret | ❌ | [PLT-049](../../../planning/backlog/07-platform-infra/PLT-049-webhook-secret-rotation-returns-no-new-secret.md) |
| C-WHK-37 | edit webhook › C-WHK-37 G a 500 on update: shown, the edit stays in the form; a refused rotation shows no secret page | ✅ |  |
| C-WHK-38 | edit webhook › C-WHK-38 G an unknown webhook id shows the not-found state on the details and edit pages | ✅ |  |
| C-WHK-39 | edit webhook › C-WHK-39 J Back with an unsaved edit asks first; saving, then reloading shows the saved value; a clean Cancel leaves | ✅ |  |
| C-WHK-40 | edit webhook › C-WHK-40 J a rotation that is turned on and never saved is a dirty form: Back asks first | ✅ |  |
| C-WHK-41 | edit webhook › C-WHK-41 K keyboard only: type in the description, Space toggles the rotation switch, Enter in a number field saves | ✅ |  |
| C-WHK-42 | edit webhook › C-WHK-42 K and L axe and raw-key scan: the edit form and the discard dialog | ✅ |  |
| C-WHK-50 | webhook status › C-WHK-50 A row menu Deactivate explains the effect, confirms, saves; the header Activate brings it back | ✅ |  |
| C-WHK-51 | webhook status › C-WHK-51 A the row menu offers only the valid transition for each status | ✅ |  |
| C-WHK-52 | webhook status › C-WHK-52 F double click the Deactivate confirm sends exactly one PATCH | ✅ |  |
| C-WHK-53 | webhook status › C-WHK-53 J Cancel and Escape on the confirm dialog send nothing | ✅ |  |
| C-WHK-54 | webhook status › C-WHK-54 G a 500 on the status change: the error is shown, no success toast, the badge is unchanged | ✅ |  |
| C-WHK-55 | webhook status › C-WHK-55 K keyboard only: row menu, Deactivate Webhook, Enter on the confirm | ✅ |  |
| C-WHK-56 | webhook status › C-WHK-56 K and L axe and raw-key scan of the confirm dialog and the toast | ✅ |  |
| C-WHK-60 | delete webhook › C-WHK-60 A Delete: the button waits for the exact URL; the endpoint is gone from the API and the list | ✅ |  |
| C-WHK-61 | delete webhook › C-WHK-61 A Delete from the row menu | ✅ |  |
| C-WHK-62 | delete webhook › C-WHK-62 F double click Delete sends exactly one DELETE | ✅ |  |
| C-WHK-63 | delete webhook › C-WHK-63 J typing the URL and pressing Cancel sends no DELETE | ✅ |  |
| C-WHK-64 | delete webhook › C-WHK-64 G a 500 on DELETE: the error is shown, still on the details page, the endpoint is kept | ✅ |  |
| C-WHK-65 | delete webhook › C-WHK-65 K keyboard only: type the URL, Tab to Delete, Enter; K and L axe and raw-key scan of the dialog | ✅ |  |
| C-WHK-66 | delete webhook › C-WHK-66 I an id that belongs to no tenant answers 404 on read, update, status, delete, subscriptions and deliveries | ✅ |  |
| C-WHK-70 | webhook events and deliveries › C-WHK-70 A the Events tab subscribes and unsubscribes one event type; the API lists it | ✅ |  |
| C-WHK-71 | webhook events and deliveries › C-WHK-71 F double click a subscribe switch sends exactly one POST | ❌ | [UIX-291](../../../planning/backlog/14-frontend/UIX-291-more-controls-send-a-second-request-on-a-double-click.md) |
| C-WHK-72 | webhook events and deliveries › C-WHK-72 G a 500 on subscribe: "Failed to subscribe", the switch goes back off | ✅ |  |
| C-WHK-73 | webhook events and deliveries › C-WHK-73 J the selected tab is part of the URL and survives a reload; Back leaves the tab | ✅ |  |
| C-WHK-74 | webhook events and deliveries › C-WHK-74 A a new endpoint has no deliveries: the empty state, Refresh sends one GET | ✅ |  |
| C-WHK-75 | webhook events and deliveries › C-WHK-75 A a delivery row shows its event, status, response and attempt; Replay posts the event and the endpoint | ❌ | [UIX-292](../../../planning/backlog/14-frontend/UIX-292-replay-on-one-endpoint-replays-to-every-active-endpoint.md) |
| C-WHK-76 | webhook events and deliveries › C-WHK-76 G a replay the server refuses (an event it does not know): "Replay failed" with the reason, no success toast | ❌ | [UIX-292](../../../planning/backlog/14-frontend/UIX-292-replay-on-one-endpoint-replays-to-every-active-endpoint.md) |
| C-WHK-77 | webhook events and deliveries › C-WHK-77 F double click Replay sends exactly one POST | ✅ |  |
| C-WHK-78 | webhook events and deliveries › C-WHK-78 K and L axe and raw-key scan: the details page on the Overview and Deliveries tabs, and the header menu | ✅ |  |
| C-WHK-79 | webhook events and deliveries › C-WHK-79 K the Events tab passes the axe scan (colour contrast of the event rows) | ❌ | [UIX-293](../../../planning/backlog/14-frontend/UIX-293-webhook-events-tab-fails-colour-contrast.md) |
| C-WHK-100 | webhooks listing › C-WHK-100 A search finds an endpoint by URL; a miss shows the empty state with no raw keys | ✅ |  |
| C-WHK-101 | webhooks listing › C-WHK-101 A the status filter narrows the list and survives a reload | ✅ |  |
| C-WHK-102 | webhooks listing › C-WHK-102 J a row opens the details page; Back returns to the same searched list | ✅ |  |
| C-WHK-103 | webhooks listing › C-WHK-103 A View Details and Edit Webhook from the row menu, and Edit from the header, reach the right pages | ✅ |  |
| C-WHK-104 | webhooks listing › C-WHK-104 A the details page shows the endpoint's settings and says the secret is not retrievable | ✅ |  |
| C-WHK-105 | webhooks listing › C-WHK-105 K keyboard only: Tab from search reaches New Webhook, Enter opens /webhooks/create | ✅ |  |
| C-WHK-106 | webhooks listing › C-WHK-106 K and L axe and raw-key scan: the listing and the row menu | ✅ |  |
| C-WHK-110 | webhooks: permission denied for a lesser role › C-WHK-110 H a webhook-endpoint:read-only admin sees the list and details but no New Webhook, Edit, status, Delete, event switch or Replay; create and edit are refused | ❌ | [UIX-290](../../../planning/backlog/14-frontend/UIX-290-menus-and-headers-offer-actions-the-role-cannot-perform-templates-webhooks-security-messaging.md) |
| C-WHK-111 | webhooks: permission denied for a lesser role › C-WHK-111 H the same admin's browser reads the endpoint without its secret and is answered 403 to create, update, status, delete, subscribe and replay; nothing changes | ✅ |  |
| C-WHK-112 | webhooks: permission denied for a lesser role › C-WHK-112 H an admin with no webhook permission gets "You don't have access" on the list and 403 from the API | ✅ |  |
| C-WHK-113 | webhooks: permission denied for a lesser role › C-WHK-113 H a webhook-endpoint:create-only admin cannot read back what they created (create does not imply read) | ✅ |  |

The Playwright HTML report for this run is [`html/index.html`](html/index.html) (open it with `npx playwright show-report <dir>/html`).
