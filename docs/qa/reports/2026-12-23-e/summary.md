# QA report

Generated 2026-12-23T05:12:37.953Z by `npm run qa:report` (web/e2e). Run status: **passed**.

Outcomes: ✅ pass, ❌ known bug (fails on a filed ticket, `knownBug()`), 💥 unexpected failure, ⚠️ flaky (passed on retry), ❓ a known-bug case that now passes (update the ticket), ⏭️ skipped.

| Area | Cases | ✅ Pass | ❌ Known bug | 💥 Fail | ⚠️ Flaky | ❓ Fixed? | ⏭️ Skipped |
|---|---|---|---|---|---|---|---|
| identity/logout | 15 | 12 | 3 | 0 | 0 | 0 | 0 |
| identity/password-reset | 31 | 30 | 1 | 0 | 0 | 0 | 0 |
| identity/registration | 55 | 47 | 8 | 0 | 0 | 0 | 0 |
| identity/sign-in | 75 | 71 | 4 | 0 | 0 | 0 | 0 |
| **Total** | 176 | 160 | 16 | 0 | 0 | 0 | 0 |

## Tickets filed from these cases

- [AUN-023](../../../planning/backlog/03-authn-mfa-sessions/AUN-023-signup-and-invite-send-the-email-as-the-username.md) — the sign-up and invitation forms send the email as the username; the database refuses "@" in a username and the invitation answers 500 "Registration failed"
- [AUN-024](../../../planning/backlog/03-authn-mfa-sessions/AUN-024-registration-context-endpoint-panics.md) — GET /registration_context panics on a nil service and answers 500 to every request, so no registration-flow link can load its requirements
- [AUN-025](../../../planning/backlog/03-authn-mfa-sessions/AUN-025-lockout-answer-carries-no-account-locked-code.md) — the lockout answer carries no account_locked code, so the page shows the throttle text and never the reset / backup-code links
- [AUN-026](../../../planning/backlog/03-authn-mfa-sessions/AUN-026-admin-unlock-does-not-unlock-sign-in.md) — POST /users/{id}/unlock answers success but the account stays locked (it clears the username and email keys, not the account key or the limiter lock)
- [AUN-027](../../../planning/backlog/03-authn-mfa-sessions/AUN-027-signup-reveals-which-emails-are-registered.md) — sign-up answers 409 for an email that has an account and 201 for one that has not: the form tells anyone which addresses are registered
- [AUN-028](../../../planning/backlog/03-authn-mfa-sessions/AUN-028-reset-link-is-mailed-to-inactive-suspended-and-pending-accounts.md) — forgot-password mails a reset link to inactive, suspended and pending accounts although the service means to skip them
- [MTN-023](../../../planning/backlog/13-multi-tenancy/MTN-023-end-session-honours-another-tenants-id-token-hint.md) — end_session on another tenant's host accepts a hint issued for a different tenant, redirects to its logout URI and revokes that tenant's session
- [UIX-246](../../../planning/backlog/14-frontend/UIX-246-unverified-email-sign-in-has-no-way-forward.md) — a sign-in with an unverified email stays on /login with "email is not verified" and no way forward
- [UIX-247](../../../planning/backlog/14-frontend/UIX-247-sign-in-password-over-128-shows-bare-validation-failed.md) — the sign-in form shows "Validation failed" and drops the server's reason
- [UIX-248](../../../planning/backlog/14-frontend/UIX-248-signup-email-limit-255-client-254-server.md) — the sign-up form allows an email of 255 characters; the server refuses anything over 254 with "email must be a valid email address"
- [UIX-249](../../../planning/backlog/14-frontend/UIX-249-verification-code-and-profile-fields-show-validator-defaults.md) — the verification code field does not filter or cap its input and shows the validator's default English ("code must be at least 6 characters")
- [UIX-250](../../../planning/backlog/14-frontend/UIX-250-profile-step-display-name-over-100-has-no-field.md) — the display name is first + " " + last and the server caps it at 100, so names the two fields each allow end in "Display name must be at most 100 characters" on a field the page does not show
- [UIX-251](../../../planning/backlog/14-frontend/UIX-251-logout-landing-page-unreachable-for-the-signed-out-user.md) — the /logout landing needs a session, so the signed-out person it exists for is bounced to /login and the client_id is dropped
- [UIX-252](../../../planning/backlog/14-frontend/UIX-252-end-session-failure-leaves-a-raw-json-page.md) — Sign out is a browser navigation to the API; when it answers 5xx the person is left on a raw JSON document

## identity/logout

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| I-OUT-01 | logout › I-OUT-01 A: the account page's Sign out ends the session: the cookie is gone, the API says 401, Back does not bring it back | ✅ |  |
| I-OUT-02 | logout › I-OUT-02 A: RP-initiated logout with an ID-token hint ends the session with no question and returns to the relying party with its state | ✅ |  |
| I-OUT-03 | logout › I-OUT-03 A: without a hint the page asks first, names the app, and Sign out then lands on the relying party | ✅ |  |
| I-OUT-04 | logout › I-OUT-04 A: Stay signed in keeps the session and leaves for the home page | ✅ |  |
| I-OUT-05 | logout › I-OUT-05 A: signed out already: the logout is idempotent and ends on the sign-in form without an error, on every alias | ✅ |  |
| I-OUT-06 | logout › I-OUT-06 F: a double click on Sign out sends one end_session navigation | ✅ |  |
| I-OUT-07 | logout › I-OUT-07 G: the server failing the logout leaves the user with a page that explains it, not raw JSON | ❌ | [UIX-252](../../../planning/backlog/14-frontend/UIX-252-end-session-failure-leaves-a-raw-json-page.md) |
| I-OUT-08 | logout › I-OUT-08 H: a post-logout address the client did not register is never followed, with or without a hint | ✅ |  |
| I-OUT-09 | logout › I-OUT-09 H: a hint that is garbled, or another client's, ends nothing and redirects nowhere | ✅ |  |
| I-OUT-10 | logout › I-OUT-10 I: a logout aimed at another tenant's host does not end this tenant's session | ❌ | [MTN-023](../../../planning/backlog/13-multi-tenancy/MTN-023-end-session-honours-another-tenants-id-token-hint.md) |
| I-OUT-11 | logout › I-OUT-11 J: reload on the confirmation keeps asking; Back after signing out does not restore the session | ✅ |  |
| I-OUT-12 | logout › I-OUT-12 K: the confirmation is keyboard-only; axe on it and on the refused landing | ✅ |  |
| I-OUT-13 | logout › I-OUT-13 L: the refused landing shows no raw key or injected text, for any error value | ✅ |  |
| I-OUT-15 | logout › I-OUT-15 H: the app sign-out is a POST with the session and the CSRF header; the same POST without the header does not end it | ✅ |  |
| I-OUT-16 | logout › I-OUT-16 A: the person who just signed out sees the signed-out page, with "Sign in again" and the client kept | ❌ | [UIX-251](../../../planning/backlog/14-frontend/UIX-251-logout-landing-page-unreachable-for-the-signed-out-user.md) |

## identity/password-reset

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| I-PWR-01 | forgot password › I-PWR-01 A: the address gets an email with a reset link, and the page says to check it | ✅ |  |
| I-PWR-02 | forgot password › I-PWR-02 B: no address: an error and no request | ✅ |  |
| I-PWR-03 | forgot password › I-PWR-03 C: an address that is not one is refused, no request | ✅ |  |
| I-PWR-04 | forgot password › I-PWR-04 D: 254 and 255 characters pass the form, 256 does not; the server takes up to 254 | ✅ |  |
| I-PWR-05 | forgot password › I-PWR-05 F: a double click on Send reset instructions sends one request and one mail | ✅ |  |
| I-PWR-06 | forgot password › I-PWR-06 G: a 500 shows an error and keeps the address; a 429 is explained | ✅ |  |
| I-PWR-07 | forgot password › I-PWR-07 A: an unknown address gets the same answer as a real one, in the same time class, and no mail | ✅ |  |
| I-PWR-08 | forgot password › I-PWR-08 H: only an active account is mailed a link; inactive, suspended and pending ones are answered alike and mailed nothing | ❌ | [AUN-028](../../../planning/backlog/03-authn-mfa-sessions/AUN-028-reset-link-is-mailed-to-inactive-suspended-and-pending-accounts.md) |
| I-PWR-09 | forgot password › I-PWR-09 I: a user of one tenant asking through another tenant gets the same answer and no mail | ✅ |  |
| I-PWR-10 | forgot password › I-PWR-10 J: reload empties the form; Back to login keeps the sign-in query | ✅ |  |
| I-PWR-11 | forgot password › I-PWR-11 K: keyboard-only request; axe on the form, its error and the sent state | ✅ |  |
| I-PWR-12 | forgot password › I-PWR-12 L: no raw translation key on the form, its errors or the sent state | ✅ |  |
| I-PWR-30 | reset password › I-PWR-30 A: the link opens the form for the account, the new password signs in, the old one does not | ✅ |  |
| I-PWR-31 | reset password › I-PWR-31 B: nothing filled: an error under each field, no request | ✅ |  |
| I-PWR-32 | reset password › I-PWR-32 C: a short password and a mismatched confirmation are refused, no request | ✅ |  |
| I-PWR-33 | reset password › I-PWR-33 D: min-1 and max+1 characters are refused on the form, from the tenant policy | ✅ |  |
| I-PWR-34 | reset password › I-PWR-34 D: a password of exactly the policy's minimum is saved by the server and signs in | ✅ |  |
| I-PWR-34 | reset password › I-PWR-34 D: a password of exactly the policy's maximum is saved by the server and signs in | ✅ |  |
| I-PWR-35 | reset password › I-PWR-35 E: the password the account already has is refused as reused, on the Password field | ✅ |  |
| I-PWR-36 | reset password › I-PWR-36 F: a double click on Reset password sends one request | ✅ |  |
| I-PWR-37 | reset password › I-PWR-37 G: a 500 shows an error and keeps the form; the link still works after; a refused password is shown on its field | ✅ |  |
| I-PWR-38 | reset password › I-PWR-38 A: a link works once; the same link a second time is invalid | ✅ |  |
| I-PWR-39 | reset password › I-PWR-39 A: a tampered link (token, signature, expiry, missing part) is invalid and changes nothing | ✅ |  |
| I-PWR-40 | reset password › I-PWR-40 A: asking again invalidates the earlier link; the newest works | ✅ |  |
| I-PWR-41 | reset password › I-PWR-41 H: a link for an account that has since been suspended does not reset it | ✅ |  |
| I-PWR-42 | reset password › I-PWR-42 I: a tenant's link cannot be re-aimed at another tenant, and a link only ever resets the account it names | ✅ |  |
| I-PWR-43 | reset password › I-PWR-43 J: reload keeps the form but empties the fields; Back after the reset does not resubmit | ✅ |  |
| I-PWR-44 | reset password › I-PWR-44 A: a return_to that points off-site is not followed after the reset | ✅ |  |
| I-PWR-45 | reset password › I-PWR-45 K: keyboard-only reset; axe on the form, its errors, the success and the invalid page | ✅ |  |
| I-PWR-46 | reset password › I-PWR-46 L: no raw translation key on any state of the reset page | ✅ |  |
| I-PWR-47 | reset password › I-PWR-47 A: the signed-in account page can send itself a reset link | ✅ |  |

## identity/registration

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| I-SGN-01 | sign-up form › I-SGN-01 A: an email and a password create the account and lead to the verification step | ❌ | [AUN-023](../../../planning/backlog/03-authn-mfa-sessions/AUN-023-signup-and-invite-send-the-email-as-the-username.md) |
| I-SGN-02 | sign-up form › I-SGN-02 A: the public API creates the account, mails a code, and the account verifies and signs in | ✅ |  |
| I-SGN-03 | sign-up form › I-SGN-03 B: nothing filled: an error under each required field, no request | ✅ |  |
| I-SGN-04 | sign-up form › I-SGN-04 B: a registration flow that asks for full name and phone requires both | ✅ |  |
| I-SGN-05 | sign-up form › I-SGN-05 C: a malformed email, a short or mismatched password and an unticked box are each refused | ✅ |  |
| I-SGN-06 | sign-up form › I-SGN-06 C: a phone number needs a country code and 7 to 15 digits | ✅ |  |
| I-SGN-07 | sign-up form › I-SGN-07 D: the email stops at 255 characters on the client, as the server has it at 254 | ❌ | [UIX-248](../../../planning/backlog/14-frontend/UIX-248-signup-email-limit-255-client-254-server.md) |
| I-SGN-08 | sign-up form › I-SGN-08 D: the server takes an email of 254 characters and refuses 255 | ✅ |  |
| I-SGN-09 | sign-up form › I-SGN-09 D: the password limits come from the tenant policy: min-1 and max+1 refused on the form, min and max accepted | ✅ |  |
| I-SGN-10 | sign-up form › I-SGN-10 D: full name stops at 255, whitespace-only counts as empty, unicode passes the form | ✅ |  |
| I-SGN-11 | sign-up form › I-SGN-11 E: a username or an email that is taken is refused with a 409, in any letter case | ✅ |  |
| I-SGN-12 | sign-up form › I-SGN-12 E: uniqueness is per tenant: the same email signs up in two tenants | ✅ |  |
| I-SGN-13 | sign-up form › I-SGN-13 E: sign-up answers an address that exists like one that does not | ❌ | [AUN-027](../../../planning/backlog/03-authn-mfa-sessions/AUN-027-signup-reveals-which-emails-are-registered.md) |
| I-SGN-14 | sign-up form › I-SGN-14 F: a double click on Create account sends one request | ✅ |  |
| I-SGN-15 | sign-up form › I-SGN-15 G: a 500 shows an error, keeps the values, claims no success | ✅ |  |
| I-SGN-16 | sign-up form › I-SGN-16 G: the server's own refusals (a common password) are shown on the Password field | ❌ | [AUN-023](../../../planning/backlog/03-authn-mfa-sessions/AUN-023-signup-and-invite-send-the-email-as-the-username.md) |
| I-SGN-17 | sign-up form › I-SGN-17 H: a tenant with self sign-up closed refuses the sign-up, and its sign-in page offers no link to it | ✅ |  |
| I-SGN-18 | sign-up form › I-SGN-18 I: an account of one tenant does not exist in another: sign-in and the emailed code are refused there | ✅ |  |
| I-SGN-19 | sign-up form › I-SGN-19 J: reload clears a half-filled form and sends nothing; the sign-in link keeps the flow | ✅ |  |
| I-SGN-20 | sign-up form › I-SGN-20 K: the form is keyboard-only and passes axe, with and without its errors | ✅ |  |
| I-SGN-21 | sign-up form › I-SGN-21 L: no raw translation key on the form, its errors or the invalid-link page | ✅ |  |
| I-SGN-22 | sign-up form › I-SGN-22 A: a registration flow's link loads its requirements from the server | ❌ | [AUN-024](../../../planning/backlog/03-authn-mfa-sessions/AUN-024-registration-context-endpoint-panics.md) |
| I-SGN-30 | email verification › I-SGN-30 A: the emailed code verifies the address; the account then signs in | ✅ |  |
| I-SGN-31 | email verification › I-SGN-31 B: no code: an error and no request | ✅ |  |
| I-SGN-32 | email verification › I-SGN-32 C: the code field takes digits only, six at most, and five digits are refused in a sentence | ❌ | [UIX-249](../../../planning/backlog/14-frontend/UIX-249-verification-code-and-profile-fields-show-validator-defaults.md) |
| I-SGN-33 | email verification › I-SGN-33 D: a six-digit code is the only length the page sends | ✅ |  |
| I-SGN-34 | email verification › I-SGN-34 G: a wrong code is refused, the page stays, the right code then works | ✅ |  |
| I-SGN-35 | email verification › I-SGN-35 G: a 500 on Verify shows an error, keeps the code, claims no success | ✅ |  |
| I-SGN-36 | email verification › I-SGN-36 F: a double click on Verify email sends one request | ✅ |  |
| I-SGN-37 | email verification › I-SGN-37 A: Resend sends a new code by email; the new one verifies | ✅ |  |
| I-SGN-38 | email verification › I-SGN-38 A: a code works once; the same code a second time is refused | ✅ |  |
| I-SGN-39 | email verification › I-SGN-39 A: asking for a code is answered alike for a stranger, an unverified and a verified address | ✅ |  |
| I-SGN-40 | email verification › I-SGN-40 H: guessing is throttled: past the credential limit the answer is 429, not another 401 | ✅ |  |
| I-SGN-41 | email verification › I-SGN-41 I: another tenant cannot verify the address with the code | ✅ |  |
| I-SGN-42 | email verification › I-SGN-42 J: reload keeps the address and empties the code; Back to login leaves without a request | ✅ |  |
| I-SGN-43 | email verification › I-SGN-43 K: keyboard-only verification; axe and raw keys on the page and its success state | ✅ |  |
| I-SGN-44 | sign-up API contract the form relies on › I-SGN-44 B: the API refuses a sign-up with nothing in it, field by field | ✅ |  |
| I-SGN-45 | sign-up API contract the form relies on › I-SGN-45 D: the API takes a 255-character username and refuses 256 | ✅ |  |
| I-SGN-50 | invitation › I-SGN-50 A: an invited person sets a password and has an account | ❌ | [AUN-023](../../../planning/backlog/03-authn-mfa-sessions/AUN-023-signup-and-invite-send-the-email-as-the-username.md) |
| I-SGN-51 | invitation › I-SGN-51 B: nothing filled: an error under each field, no request | ✅ |  |
| I-SGN-52 | invitation › I-SGN-52 C: a mismatched confirmation and a short password are refused, no request | ✅ |  |
| I-SGN-53 | invitation › I-SGN-53 D: password limits from the tenant policy: min-1 and max+1 refused, min and max sent | ✅ |  |
| I-SGN-54 | invitation › I-SGN-54 F: a double click on Create account sends one request | ✅ |  |
| I-SGN-55 | invitation › I-SGN-55 G: a 500 shows an error and keeps the form | ✅ |  |
| I-SGN-56 | invitation › I-SGN-56 G: a wrong token, a link with parts missing, or a revoked invitation cannot be used | ✅ |  |
| I-SGN-57 | invitation › I-SGN-57 H: signed in as someone else, the invitation asks to sign out first | ✅ |  |
| I-SGN-58 | invitation › I-SGN-58 I: an invitation makes its account in the invited tenant wherever the link is opened, and works once | ✅ |  |
| I-SGN-59 | invitation › I-SGN-59 K: keyboard-only, axe and raw keys on the invitation form and its errors | ✅ |  |
| I-SGN-60 | profile step › I-SGN-60 A: first name, last name and gender are saved on the account | ✅ |  |
| I-SGN-61 | profile step › I-SGN-61 B: nothing filled: an error under each field, no request | ✅ |  |
| I-SGN-62 | profile step › I-SGN-62 D: a last name over 100 characters is refused on the form; unicode names are saved | ✅ |  |
| I-SGN-63 | profile step › I-SGN-63 F + G: a double click sends one request; a 500 shows an error and keeps the values | ✅ |  |
| I-SGN-64 | profile step › I-SGN-64 K: the step is keyboard-only; axe and raw keys with and without errors | ✅ |  |
| I-SGN-65 | profile step › I-SGN-65 J: reload on the profile step stays on it; the half-typed names are gone and nothing is sent | ✅ |  |
| I-SGN-67 | profile step › I-SGN-67 D: a first and a last name of 100 characters each, as the fields allow, are saved | ❌ | [UIX-250](../../../planning/backlog/14-frontend/UIX-250-profile-step-display-name-over-100-has-no-field.md) |

## identity/sign-in

| Case | Title | Outcome | Ticket |
|---|---|---|---|
| I-LGN-01 | password sign-in › I-LGN-01 A: a username signs in, lands on the account, and the session is live | ✅ |  |
| I-LGN-02 | password sign-in › I-LGN-02 A: the email address signs in as well as the username | ✅ |  |
| I-LGN-03 | password sign-in › I-LGN-03 A: login_hint pre-fills the identifier; the links keep the query | ✅ |  |
| I-LGN-04 | password sign-in › I-LGN-04 A: the page and the browser tab say what they are | ✅ |  |
| I-LGN-05 | password sign-in › I-LGN-05 B: both fields empty: an error under each, both invalid, no request | ✅ |  |
| I-LGN-06 | password sign-in › I-LGN-06 B: one field empty: only that field is flagged, no request | ✅ |  |
| I-LGN-07 | password sign-in › I-LGN-07 C: the identifier takes a username or an email, so no format rule applies | ✅ |  |
| I-LGN-08 | password sign-in › I-LGN-08 D: the identifier stops at 255 characters on the client; 255 reaches the server | ✅ |  |
| I-LGN-09 | password sign-in › I-LGN-09 D: whitespace, unicode and padded identifiers get the same refusal as a stranger | ✅ |  |
| I-LGN-10 | password sign-in › I-LGN-10 D: the password stops at 128 characters on the server, and says why | ❌ | [UIX-247](../../../planning/backlog/14-frontend/UIX-247-sign-in-password-over-128-shows-bare-validation-failed.md) |
| I-LGN-11 | password sign-in › I-LGN-11 F: a double click on Sign in sends one request | ✅ |  |
| I-LGN-12 | password sign-in › I-LGN-12 G: a 500 shows an error, keeps the values and re-enables the button | ✅ |  |
| I-LGN-13 | password sign-in › I-LGN-13 G: wrong credentials: one message, the form stays | ✅ |  |
| I-LGN-14 | password sign-in › I-LGN-14 H: suspended, inactive and pending accounts cannot sign in, with the right password | ✅ |  |
| I-LGN-15 | password sign-in › I-LGN-15 H: an account that is activated again can sign in | ✅ |  |
| I-LGN-16 | password sign-in › I-LGN-16 H: an unverified email is sent to the verification step, not signed in | ❌ | [UIX-246](../../../planning/backlog/14-frontend/UIX-246-unverified-email-sign-in-has-no-way-forward.md) |
| I-LGN-17 | password sign-in › I-LGN-17 H: a client that has been disabled signs nobody in | ✅ |  |
| I-LGN-18 | password sign-in › I-LGN-18 I: a user of one tenant cannot sign in on another tenant, by host or by client | ✅ |  |
| I-LGN-19 | password sign-in › I-LGN-19 J: reload clears the form; a signed-in browser is not shown the form again | ✅ |  |
| I-LGN-20 | password sign-in › I-LGN-20 K: Tab order and Enter sign in without a pointer; axe on the form and its error | ✅ |  |
| I-LGN-21 | password sign-in › I-LGN-21 K: the empty-submit errors are announced and the page passes axe | ✅ |  |
| I-LGN-22 | password sign-in › I-LGN-22 L: no raw translation key on /login, with errors, or on the redirect shell | ✅ |  |
| I-LGN-30 | lockout › I-LGN-30 A: five wrong passwords lock the account; the right one is refused while locked | ✅ |  |
| I-LGN-31 | lockout › I-LGN-31 A: an admin unlock lets the right password in again | ❌ | [AUN-026](../../../planning/backlog/03-authn-mfa-sessions/AUN-026-admin-unlock-does-not-unlock-sign-in.md) |
| I-LGN-32 | lockout › I-LGN-32 H: the lockout is the account's, not the browser's: another IP is refused too | ✅ |  |
| I-LGN-33 | lockout › I-LGN-33 A: a name that does not exist is counted and locked like a real one, step for step | ✅ |  |
| I-LGN-34 | lockout › I-LGN-34 A: a locked sign-in offers the way out: reset the password or use a backup code | ❌ | [AUN-025](../../../planning/backlog/03-authn-mfa-sessions/AUN-025-lockout-answer-carries-no-account-locked-code.md) |
| I-LGN-40 | rate limit › I-LGN-40 G: past the credential limit the form shows a throttle message, not a raw error | ✅ |  |
| I-LGN-41 | rate limit › I-LGN-41 A: the throttle is per IP: another IP signs in at the same moment | ✅ |  |
| I-LGN-50 | account enumeration › I-LGN-50 A: sign-in answers a stranger and a wrong password alike, in the same time class | ✅ |  |
| I-LGN-51 | account enumeration › I-LGN-51 A: a suspended account answers a wrong password like a stranger; only the right password learns the state | ✅ |  |
| I-LGN-60 | open redirects › I-LGN-60 A: a return_to that points off-site is ignored after sign-in | ✅ |  |
| I-LGN-61 | open redirects › I-LGN-61 A: an authorize request with an unregistered redirect_uri never redirects there | ✅ |  |
| I-LGN-62 | open redirects › I-LGN-62 A: a registered redirect_uri is followed, with the state the relying party sent | ✅ |  |
| I-LGN-70 | MFA step › I-LGN-70 B: Verify stays disabled until the code is complete: nothing is sent | ✅ |  |
| I-LGN-71 | MFA step › I-LGN-71 C: the code field takes digits only and no more than six | ✅ |  |
| I-LGN-72 | MFA step › I-LGN-72 G: a wrong code is refused, the step stays, the right code then signs in | ✅ |  |
| I-LGN-73 | MFA step › I-LGN-73 F: a double click on Verify sends one request | ✅ |  |
| I-LGN-74 | MFA step › I-LGN-74 G: a 500 on Verify shows an error and keeps the code | ✅ |  |
| I-LGN-75 | MFA step › I-LGN-75 A: a code that was used is refused the second time (single use) | ✅ |  |
| I-LGN-76 | MFA step › I-LGN-76 A: a backup code works once and then never again | ✅ |  |
| I-LGN-77 | MFA step › I-LGN-77 J: reload on the MFA step goes back to the password form and sends nothing | ✅ |  |
| I-LGN-78 | MFA step › I-LGN-78 J: Cancel returns to the password form with the challenge dropped | ✅ |  |
| I-LGN-79 | MFA step › I-LGN-79 K: the step is keyboard-only and passes axe; no raw keys | ✅ |  |
| I-LGN-80 | forced password change › I-LGN-80 A: the new password is set, signs in, and the temporary one is dead | ✅ |  |
| I-LGN-81 | forced password change › I-LGN-81 B: both fields empty: an error each, no request | ✅ |  |
| I-LGN-82 | forced password change › I-LGN-82 C: a confirmation that differs is refused, no request | ✅ |  |
| I-LGN-83 | forced password change › I-LGN-83 D: the length limits come from the tenant policy: min-1 and max+1 refused, min and max accepted | ✅ |  |
| I-LGN-84 | forced password change › I-LGN-84 D: a password of exactly the minimum length is accepted by the server | ✅ |  |
| I-LGN-85 | forced password change › I-LGN-85 F: a double click on Set new password sends one request | ✅ |  |
| I-LGN-86 | forced password change › I-LGN-86 G: a 500 is shown and the values are kept; a password the server refuses is shown on the page | ✅ |  |
| I-LGN-87 | forced password change › I-LGN-87 J: reload mid-step goes back to the sign-in form; Back to sign in does too | ✅ |  |
| I-LGN-88 | forced password change › I-LGN-88 K: keyboard-only, axe with the errors shown, no raw keys | ✅ |  |
| I-LGN-90 | SMS sign-in page › I-LGN-90 B: no number: Send Code is not offered and Enter sends nothing | ✅ |  |
| I-LGN-91 | SMS sign-in page › I-LGN-91 C: a number that is not a phone number is refused by the server, with a message | ✅ |  |
| I-LGN-92 | SMS sign-in page › I-LGN-92 A: a number nobody owns gets the same answer as a real one (no enumeration) | ✅ |  |
| I-LGN-93 | SMS sign-in page › I-LGN-93 B: the code needs six digits before Verify & Sign In is offered; wrong codes are refused | ✅ |  |
| I-LGN-94 | SMS sign-in page › I-LGN-94 K: axe and raw keys on both states of the page | ✅ |  |
| I-LGN-100 | backup-code recovery page › I-LGN-100 B: empty form: Recover Account is not offered and Enter sends nothing | ✅ |  |
| I-LGN-101 | backup-code recovery page › I-LGN-101 C: an email that is not one is refused on the field | ✅ |  |
| I-LGN-102 | backup-code recovery page › I-LGN-102 G: a wrong backup code is refused and the code field keeps what was typed | ✅ |  |
| I-LGN-103 | backup-code recovery page › I-LGN-103 A: the bare /recovery link of the lockout page works: the tenant's own client is used | ✅ |  |
| I-LGN-104 | backup-code recovery page › I-LGN-104 K: axe and raw keys on the recovery form | ✅ |  |
| I-LGN-110 | magic link › I-LGN-110 A: the link arrives by email, signs in once, and then is dead | ✅ |  |
| I-LGN-111 | magic link › I-LGN-111 B: the sign-in link button needs the identifier first | ✅ |  |
| I-LGN-112 | magic link › I-LGN-112 C: a username is not an address: the link needs an email | ✅ |  |
| I-LGN-113 | magic link › I-LGN-113 A: an address nobody owns sees the same page and no mail is sent | ✅ |  |
| I-LGN-114 | magic link › I-LGN-114 F: a double click on the link button sends one request and one mail | ✅ |  |
| I-LGN-115 | magic link › I-LGN-115 G: a tampered or incomplete link shows the invalid-link state, not a session | ✅ |  |
| I-LGN-116 | magic link › I-LGN-116 K: keyboard-only request, axe and raw keys on the "check your email" state | ✅ |  |
| I-LGN-120 | static pages › I-LGN-120 K: /account-locked passes axe and has no raw keys | ✅ |  |
| I-LGN-121 | static pages › I-LGN-121 K: /too-many-requests passes axe and has no raw keys | ✅ |  |
| I-LGN-122 | static pages › I-LGN-122 K: /tenant-unavailable passes axe and has no raw keys | ✅ |  |
| I-LGN-123 | static pages › I-LGN-123 K: /no-access passes axe and has no raw keys | ✅ |  |
| I-LGN-124 | static pages › I-LGN-124 K: an unknown address shows the 404 page to a signed-in user and the sign-in form to a guest | ✅ |  |

The Playwright HTML report for this run is [`html/index.html`](html/index.html) (open it with `npx playwright show-report <dir>/html`).
