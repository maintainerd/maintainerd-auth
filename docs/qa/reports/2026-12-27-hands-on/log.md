# Hands-on test, 2026-12-27: bugs, fixes and evidence

This is the running record of the hands-on test of the console and the identity app that leads to v0.2.1. **It is updated and pushed after every round**, so the work can be picked up from here on any machine. Times are Manila time.

- Branch `oau-047-third-party-sign-in`, pull request #245. All fixes ship together as v0.2.1.
- What was tested: a build of the branch behind nginx on an empty database, one tenant (Acme), five users, an app on another domain (Pinelog), a mail sink and an SMS provider that refuses every message.
- How: a real browser (Chromium) driven step by step, each page looked at as a picture, plus an automatic accessibility and layout check of every page.
- Pictures stay in the test workspace, to keep the repository small. What a picture showed is written down here.

## Where we are

| Round | Subject | State |
|---|---|---|
| 1 | Every main feature once, as a normal user would | Done |
| 2 | Look and accessibility of every page, in three sizes and both themes | Done |
| 3 | Break every form | Done |
| 4 | Odd situations: two tabs, back, refresh, expired session, no connection | Done |
| 5 | Permissions and other tenants' data | Done |
| 6 | GitHub's scan findings, and every package up to date | Done |
| 7 | Upgrade from v0.2.0 with data, and v0.2.0 on the new database | Done |
| 8 | All scenarios once more on the final build | Done: all pass, see the [test report](../../../releases/v0.2.1/test-report.md) |
| 9 | Release v0.2.1, check it, update the demo | Done on 2026-12-28, 22:40 |

The scripts of the final pass are in [tools/final/](tools/final/), with the paths of the test workspace, so that the test can be set up again. The small scripts of the earlier rounds, which are named below as proof, are in the evidence package of the release.

**Next step:** see the last entry of the [Diary](#diary).

## Bugs

Each has a ticket in `docs/planning/backlog/` with the details. "Proof" is what shows the fix works. "Seen again" means the same steps were repeated by hand on a new build.

| # | Ticket | Severity | What went wrong, and how to see it | Fix | Proof | Commit |
|---|---|---|---|---|---|---|
| 1 | OAU-047 | High | Sign in for an app on another domain: the password is accepted, then the login page is back. | The browser session belongs to the tenant's login app; the outside app gets its own tokens. | `session_client_test.go`, `cross_site_test.go`, `other-domain.spec.ts`; seen again with Pinelog | dee500e2 |
| 2 | UIX-332 | Medium | One sign-in shows up to eight different loading screens (reported by the owner). | One loading screen in both apps. | Recorded frame by frame before and after | dee500e2 |
| 3 | UIX-333 | High | Close the setup wizard after the tenant step and open the console again: a sign-in page, and no account to sign in with. A wrong setup token shows a message for programmers. | The wizard continues where it stopped; the token error is on its field. | `boot.test.ts`, C-SET cases; seen again | cc7c32c5 |
| 4 | OAU-048 | High | The console waits five seconds on every session renewal. The browser refuses the hidden renewal page because of the console's own security header. | The header allows the login app of the same deployment. | `internal/webui` tests; seen again, no wait | 987ba5f0 |
| 5 | OAU-049 | Medium | An app sends a user without a profile to sign in; after the profile step they are on the account page, not in the app. | The app's request is kept. | `postAuthRoute` tests; seen again | 987ba5f0 |
| 6 | UIX-334 | High | Every error box of the login app is grey, like a note. "invalid credentials" in lower case. | Red errors, amber warnings, plain sentences. | Unit tests; seen again | 987ba5f0, 48dd8095 |
| 7 | UIX-335 | High | A new owner saves a sensitive setting: the dialog closes and the form stays busy until a reload. | The dialog says a second factor is needed and links to it. | Unit tests of both apps; seen again | 275a9457 |
| 8 | UIX-336 | High | A user made by an admin signs in: "Enter the code sent to …", but no email was sent. | The code is sent; the page asks for the address after a username. | `VerifyEmailPage` tests; the email arrived in the mail sink | 48dd8095 |
| 9 | UIX-337 | Low | A user without console rights sees dashboard links that end in "You don't have access". | Links follow the role. | Dashboard tests; seen again as noah.lee | c53bac16 |
| 10 | UIX-338 | Medium | Leave a field wrong and press Save: nothing happens the first time, because the button moves away. | The press keeps its place. The browser's own pop-ups are gone too. | `submitClicks` tests; seen again | 460b1499 |
| 11 | UIX-339 | Medium | "Slack" is refused as an app name (eight letters needed). Four switches do nothing. The issuer shows "Lula", an old name. | Two letters are enough, the switches are gone. | Client and MFA form tests; seen again | 460b1499, 34073daa |
| 12 | AUN-031 | Medium | One wrong current password counts as two wrong tries. | It is sent once. | Client tests of the identity app; request list of the browser | 3f927da0 |
| 13 | AUN-032 | Medium | Two sessions look the same; revoking "the other one" can sign you out. | "This device" is marked and first. | Session tests; seen again | 3f927da0 |
| 14 | AUN-033 | Medium | "Code sent" although the SMS provider refused it. | "The code could not be sent." Phone numbers need a country code. | `sms/otp_test.go`, account and MFA tests; seen again with the refusing provider | 34073daa |
| 15 | PLT-062 | Low | "Last used" is eight hours in the future on a server in Manila time. | Times are written in UTC. | Unit tests; database and page compared | 34073daa |
| 16 | UIX-340 | Low | Open Security › Signing Keys from a link: the open tab is out of sight. | The open tab scrolls into view. | `DetailTabs.test.tsx`; seen again | 34073daa |
| 17 | UIX-341 | Medium | Every browser tab is called "Maintainerd"; three help links go nowhere; two main regions, unnamed menu; blank member names. | Named tabs, working links, one page structure, names shown. | `PageTitle` tests; the automatic check of 74 pages has no serious finding | cdf2d2c0 |
| 18 | UIX-342 | Medium | On a phone (390 pixels): the menu of a list row floats in the middle, filter and new buttons have no name (20 pages), "Mark compromised" covers the key's name, the provider form is 58 pixels too wide. | The layouts stack and fill the screen. | The check of 74 pages again: 0 critical findings, none too wide; 14 pages looked at | 41cbd44c |
| 19 | UIX-343 | Low | A screen reader cannot list the sections of a console page. | Card titles are headings. | See the diary | 148a09ec |
| 20 | UIX-344 | Medium | An admin exists but setup is not marked complete: the wizard and the console send the visitor to each other for ever. Caused by the fix of UIX-333 and caught by browser test C-SET-30. | The console stays on the sign-in page. | `boot.test.ts`, C-SET-30 | 148a09ec |
| 21 | PLT-063 | Medium | Port 443 is in use, setup.sh says to free it and run it again; the second run starts everything and nothing answers. Found in CI run 52125225496. | The leftover container is removed. | CI job "Docker image", which meets the taken port now and then | 148a09ec |
| 22 | UIX-345 | Medium | On a tablet (820 pixels) the "Columns" and "New" buttons of 20 lists are past the right edge, up to 152 pixels. The name in the top bar is cut off. A phone has no page search. | The menu starts closed on a tablet, the buttons wrap, the search is an icon on a phone. | The check of 74 pages at 820 pixels again: none too wide | 558e88cb |
| 23 | PLT-064 | High | People behind one internet address (an office, a school) lock each other out: the 11th sign-in or session renewal of a minute is refused, even when every password is right. Seen when the test opened login pages quickly. | Only failed attempts count per address (20 a minute, also when sent at once). Sign-ups and requests that send a message keep the strict limit. All limits can be set. | `rate_limit_failures_test.go`: 100 good sign-ins pass, the failed burst of 40 is cut at the limit | e8bdbcfa |
| 24 | UIX-346 | Medium | Dark theme: small grey text in list cards ("RS256", "Added: Dec 27, 2026") is too faint to read. | It takes the theme's own muted colour. | `consoleTheme.test.ts`; the check of these pages again | 66cd1a60 |
| 25 | UIX-347 | Medium | Login and account app: on a phone the sign-out button has no name, the menu hides six entries, text beside buttons is one word wide, the data page is too wide. Enter does nothing when adding a second factor or a phone, or in the console's confirmation dialogs. No page links to the phone number page. After signing out the page says "Signing out" for ever. | Layouts stack; the forms are real forms; the security page shows username and phone; "You're signed out". | The check of 47 pages in three widths again: no critical finding, none too wide; 20 account pages looked at | 2c9bed41 |
| 26 | PLT-065 | High | Text messages through Vonage or Amazon SNS can never be sent: the keys that were saved do not reach the service. A setup without a number or a key is saved and shown as active. "Test mode" does nothing, messages go to real people. | Each service gets its own settings, incomplete setups are refused on the field, the switch is gone. | `provider_config_test.go` (stand-ins for both services), C-MSG-47; the form tried again. **Not proven with a real account** | 209e3a88 |
| 27 | PLT-066 | Low | Text with an invisible NUL character: "server error" (500) on the SMS form. | A clear refusal (400). | `classify_test.go` | 209e3a88 |
| 28 | UIX-348 | Low | "1.5" in the session, token, lockout, threat and MFA settings: "Invalid request body". "totp_issuer is a required field". The focus stays on the last field instead of the first error. | Whole numbers are asked for on the field, the focus goes to the first error. | Form robot, 7 settings forms again: every value refused on its field, focus on the first | 209e3a88 |
| 29 | UIX-349 | Low | With more than ten records the one just created is not on the page. The user list has no emails. A taken name says "Billing auth client already exists", and an API called "billing-service" marks the Service field. | Newest first, emails shown, "A client named billing already exists" on the name. | `serverErrors.test.ts`; seen again | bdb0a2ca |
| 30 | UIX-350 | Low | The longest allowed names make the detail and edit pages up to 2,000 pixels too wide. | They wrap. | All tabs of five record types at 1280 and 390 pixels | d800ccf6 |
| 31 | PLT-067 | Medium | The quickstart's web server knows only the first company's addresses; the second one's console and sign-in page do not open. | It serves every company's addresses. | Second tenant opened in the browser | ed4f385a |
| 32 | TEN-031 | High | A new company's first owner cannot be invited from the console ("Member" and "Admin" only), and the invitation link says "Sign-in is unavailable". | "Owner" is offered first, the link opens the sign-up form, the company becomes active. | Invited, accepted, signed in as olga@globex.test | b5f767bc, 1c0a3fe6 |
| 33 | UIX-351 | Low | The invitation does not name the company; the profile step insists on a gender. | The company is named, gender is optional. | Seen in the mail and on the form | 1c0a3fe6 |
| 34 | AUN-034 | High | The invited owner cannot do anything important: a second factor is demanded, and setting one up demands a second factor. | Only second factors that the company allows count. | Olga set up an authenticator app and confirmed with it; tests for each combination | 81161408 |
| 35 | UIX-352 | Low | After a refused save the cursor jumps to the first error a tenth of a second later, even when the person is already correcting another field, so letters land in the wrong one. Found by a failing browser test in CI (52146023028). | It jumps at once, and never after the person has gone on. | `submitClicks.test.ts`; four quick corrections by hand, each saved on the first click | ba67ce5a |
| 36 | TEN-032 | Medium | In a company's own console "Add Member" says "All active users have already been added", whoever exists. Removing somebody advises "Add them again to restore access", which does not work. | It lists the company's own users, says why a list is empty, and the text names the steps that work. | Added, removed, activated and added again by hand; `AddMemberDialog.test.tsx` | 20639d0a |
| 37 | MTN-024 | Medium | A member made "Admin" sees "You don't have access" everywhere. | Admin brings the full administration role and loses it with the role; only the owner makes admins. | Sam as Admin: full menu; ten attempts against the owner refused; `TestTenantMemberService_AdminHoldsSuperAdmin` | 20639d0a |
| 38 | AUN-035 | Medium | An administrator can remove the owner's second factor. | Refused, like every other change to the owner's account. | 200 before, 403 after, for both addresses; all other user routes tried against the owner | 20639d0a |
| 39 | UIX-353 | Low | After handing over a company the old owner keeps all menus and reads "You are not a member". | The rights are read again after a refusal. | Handed over three times by hand, one success message and a clean page | 20639d0a |
| 40 | TEN-033 | High | With maintenance mode on, or a request limit of 1, the owner who signs out cannot sign in again to switch it off; in the first company that is the whole installation. Visitors read "unable to connect to our servers" instead of the message, and "Try again" never leaves the page. | Signing in to the console works, whoever may change the setting passes, the message is shown, "Try again" goes back. | Both companies: on, sign out, sign in, off, a waiting visitor gets back in; `TestAuthEndpointMaintenance_OperatorSignInOnTheIdentityHost` | baeff8d7 |
| 41 | IDP-052 | Medium | An IP rule against one's own address is saved and locks the whole company out. | Refused with the reason. | Two such rules by hand before and after; 14 cases in `TestIPRestrictionRuleService_RefusesToBlockYourself` | baeff8d7 |
| 42 | UIX-354 | Low | A sign-in stopped by a rate limit shows the empty form again, without a reason. | The form says why. | `useAuth.session.test.tsx` | baeff8d7 |
| 43 | AUN-036 | Medium | "Notify User On Lockout" is on, an account gets locked, no email arrives. The wait is always the full 30 minutes. | An email to the holder; the wait is what is left. | Locked by hand: "Security alert for your account" arrived; `TestLockoutNotice`, `TestLockedAnswerSaysWhatIsLeft` | 6b5ef966 |
| 44 | UIX-355 | Low | "You can try again in 1,799 seconds", and the form stays off for everybody, also after an administrator unlocked the account. | "30 minutes", and the form stays usable. | Locked, unlocked by the administrator, signed in without a reload | 6b5ef966 |
| 45 | IDP-053 | Low | An expired invitation is listed as "Pending"; its page reads "Invite has expired Ask whoever invited you". | "Expired" at once, and it can be sent again. | One made to expire, list and link looked at; `types_test.go` | 6b5ef966 |
| 46 | AUN-037 | Low | A backup code read from paper is refused: `O` or `0`, capital or not. | `xxxxx-xxxxx` without look-alikes; capitals and spaces do not matter. | Typed in capitals with spaces on the recovery page: accepted; an old code too; `TestRedeemBackupCode` | 87e3399e |
| 47 | IDP-054 | High | As the owner of Globex: Delete account, password, done. The company has no owner any more. | Refused: "Transfer the ownership to another member before you delete your account". | Seen again on a new build, refused, still signed in; `TestAccountService_DeleteAccount` | 87e3399e |
| 48 | UIX-356 | Medium | Account pages open in two tabs, signed out in one. The other still shows name and email, and "No active sessions found". | It goes to the sign-in page. | The same steps again: "Welcome back" after the first click; `boot.test.ts`, `queryClient.test.ts`, `loadFailures.test.tsx` (10 pages) | 87e3399e |
| 49 | OAU-050 | High | An app asks Noah to approve a sign-in. The email names "the login portal" but has no link, and no page lists the request. | The email leads to the request. | Seen again: mail, link, "Confirm sign in to Intranet", Approve, the app gets its token; the same link again is refused | 837eeb6f |
| 50 | UIX-357 | Low | Device code typed as `vfsv 6z57`: "not valid". Approval page: "auth_req_id not found". | Accepted; plain words. | Typed again without the dash: accepted; `TestOAuthDeviceVerifyRequestDTO_AcceptsACodeAsTyped` | 837eeb6f |
| 51 | IAM-047 | Medium | As the owner: a registration flow with the role "editor", which I made: "You cannot grant roles you do not possess". The same for invitations. | Allowed for whoever could assign the role to a user. | Flow made, Nina signed up and Quinn was invited: both are editors; `TestUserService_MayGrantRole` | 8061ea4b |
| 52 | IDP-055 | Medium | Nina signs up, the phone number is required, she verifies her email: the number is gone. "+63 917 …" and "+63917…" count as two numbers. | Kept, and one number. | Petra with "+63 917 555-0177": stored as +639175550177 and still there after verifying; the same number again is refused | 8061ea4b |
| 53 | IDP-056 | High | Nina signs in with Acme, her address has a Globex account. "Sign in to continue", she does, and lands on her profile. Nothing is linked. | Back to "Link Acme staff account". | Seen again: linked, and the next sign-in with Acme goes straight in; two cases in `postAuthRoute.test.ts` | ce0ea77e |
| 54 | IDP-057 | High | Linked accounts → Add account → Acme staff: "redirect_uri is not registered for this client". | To the provider and back: "Account connected". | Seen again, connected and disconnected; `TestStartIdentityLink_ReturnAddress`, `TestOAuthAuthorizeService_LinkReturnURL` | ce0ea77e |
| 55 | UIX-358 | Low | "Link your Maintainerd account" for the provider "Acme staff"; two entries "Maintainerd" in the list, neither can be removed. | The name of the provider; only the built-in one stays. | Seen again on both pages; `LinkedIdentitiesPage.test.tsx` | ce0ea77e |
| 56 | AUN-038 | Medium | Petra uses text messages as second factor. There are no backup codes for her anywhere. | Two-Factor Auth → Backup codes. | Made ten with text messages only; `BackupCodesPage.test.tsx` | 7b7e0b71 |
| 57 | UIX-359 | Low | Sign in with SMS, number "0917": "Validation failed". After sending to a wrong number it cannot be changed. | "Enter a phone number with country code"; "Use a different number". | Typed again; `SMSLoginPage.test.tsx` | 7b7e0b71 |
| 58 | IAM-048 | Low | A policy resource with a space was saved and could never match; Description looked required | Refused on its field; no star | Go test + by hand | 2877b34b |
| 59 | PLT-068 | High | A webhook receiver that redirects got an empty GET, and the delivery was marked Success: event lost | Redirects are not followed; shown as failed with the reason and retried | Go tests + real HTTPS receiver answering 302 | 2877b34b |
| 60 | UIX-360 | Medium | Failed deliveries gave no reason; Replay reached a switched-off webhook; quarantine and switched-off events were not explained; wrong hint in the form; /webhooks was a 404 | Plain reasons and states, replay refused with the reason, notices, right hint, addresses work | Go + web tests + by hand | 2877b34b |
| 61 | UIX-361 | Medium | Errors like "Issuer url issuer_url must not…"; a duplicate workload trust blamed on the name; the page did not say which client the token acts as, and understated what it carries | Plain field names, the real cause on the right field, client linked, honest text | Go + web tests + by hand | 13bd7969 |
| 62 | PLT-069 | High | Invitation, reset and code templates could be saved without the link or code, or with a variable that breaks sending; mail host accepted a URL or spaces; "password unchanged" shown with none stored | Refused with the reason on the field; honest password hint; switch-off window says what follows | Go tests + by hand | 6105e9ac |
| 63 | UIX-362 | Medium | New primary colour left the sign-in and other buttons blue; Create button settings had no effect; "#zzz" saved as a colour; no active theme after deleting the active one | Buttons follow, wrong colours refused by name, built-in theme takes over | Go + web tests + by hand | ae610cbb |
| 64 | DAT-031 | High | Sign-in log, details and export named no user; a locked account neither; CSV could run a formula sent as user agent; audit log opened with the oldest entry | User column, search by email, names in the export, safe cells, newest first | Go + web tests + by hand | 21a39865 |
| 65 | UIX-363 | High | Searching from page 5 of any list said "No results"; a page past the end was empty; `_` matched everybody; Ctrl K did not know nine pages, nor "password policy" | Starts at page 1; last page shown; terms taken literally; all pages found by words | Web tests + by hand | 402c28ac |
| 66 | IDP-058 | High | An irreversible erasure scheduled by an admin left no trace on the user's page and could not be cancelled | Notice with the date and a cancel button; new read and cancel endpoints; audited | Go + web tests + by hand | 4633ed74 |
| 67 | UIX-364 | Medium | A read-only role saw Add, Revoke, Disconnect, Reset MFA and Replay buttons that can only fail; an error on the settings page | Each action asks for its own permission; the member list fails quietly | web tests + by hand as viewer | b2364281 |
| 68 | OAU-051 | Medium | An app could not register itself the standard way: an internal number and a needless redirect address were demanded, errors in our own shape, `scope` missing, wildcard host accepted | Follows RFC 7591 | Go tests + 19 requests by hand | b2364281 |
| 69 | UIX-365 | Medium | Offline: lists said "No users yet", a save span forever, a page claimed a new version; the menu and the back button dropped unsaved text without asking | Clear message, text kept, page opens again by itself; every way out asks | web tests + by hand, both apps | dd86c5c7 |
| 70 | MTN-025 | Medium | Deleting a company while its owner works: "token is not valid for the management API", then "Service unavailable, usually temporary" for everybody at that address | Signed out; "Nothing here at this address"; honest delete dialog | Go + web tests, 3 throwaway companies by hand | d931ba13 |
| 71 | UIX-367 | Low | SMS settings: missing fields reported one by one, the old provider's account kept after switching | All at once, cleared | web tests + 24 tries by hand | d931ba13 |
| 72 | TEN-034 | Medium | An app's token lifetime of -5 or "x" was "saved" and dropped, 99999999999 was a server error; same crash for the SMS limit and connection order | Refused with the allowed range | Go + web tests, 11 values by hand | d931ba13 |
| 73 | UIX-366 | Low | Pop-up messages had the library's font and colors, not the app's | Design and dark theme apply | computed styles + pictures | d931ba13 |
| 74 | UIX-368 | Low | Login app: "Validation failed" without a reason, a user name of spaces was sent, a button that did nothing | The field and the rule are named | web tests + 84 tries by hand | 605b366b |
| 75 | UIX-369 | High | Saving any field of a user turned their custom data into text; users with a key like `employee_id` could not be edited; the last custom field could not be removed; all behind "saved" | Untouched data goes back as it came | web tests + 17 cases against the database | c2015b63 |
| 76 | UIX-370 | Medium | Token settings: a label of the second list ticked the box of the first; focused tabs were invisible; no way past the menu by keyboard; five layouts broke at 400 % zoom | Own ids, visible ring, skip link, wrapping layouts | web tests + every page by keyboard and at 200 / 400 % | 7d21def9 |
| 77 | UIX-371 | Medium | Edit forms said "may have been removed" when the server was down or access was refused; the event route form opened empty; the same failure showed twice; Back right after a save could stay on the list (3 of 8 tries) | The page says which of the three it is, once, with "Try again" for an outage; Back works | `gone.mjs` 128 of 128 pages, `polb.mjs` 8 of 8 | 6370d186 |
| 78 | UIX-372 | High | The app's settings did not load, the form opened with defaults, and the save erased the real ones; a sign-up flow lost its roles the same way | The form does not open until everything has loaded, and says why | `wipe.mjs`, database compared before and after each save | 6370d186 |
| 79 | AUN-039 | High | Sign in from an app, later open the login page in the same tab: every second factor was refused with "Authentication failed" | All steps of a sign-in name the same app | `tools/final/f03.mjs`, cases MFA-08 and MFA-11 | dadb0bec |
| 80 | UIX-373 | Low | The rows to pick a role showed only a faint tint when reached with the Tab key | The same blue ring as every other control | `tools/final/f07.mjs`, case KBD-01 | 71ccc576 |

Smaller corrections without a ticket: labels of gender and language on the profile page; "unknown transport" on a passkey; an error that stayed when changing the sign-in method; the security page showed an old email; the wording when a role is already assigned; a cut-off message in empty lists on a phone (caused by UIX-342 and fixed in the next commit).
- Edit registration flow: a very long new name made the page 43,000 pixels wide (the warning about the changed link).

## Tested

By hand, and working after the fixes above.

**Setup:** empty fields, bad values, wrong token, leaving and coming back, closed after completion.

**Identity app:** sign-in with a right, wrong and unknown account; active, inactive and suspended accounts; forced password change; email verification; forgotten password with a used link and an unknown address; profile step; sign-up (empty, weak, not matching, existing email, new); authenticator app (add, sign in, wrong code); trusted device; backup codes (use, use again, new ones); passkey (add, sign in); email code; adding a phone; magic link and its second use; consent allow, deny and withdraw; sign-in for an app on another domain; profile edit and second profile; change of password, username and email; ending sessions; preferences; data export.

**Console:** email and SMS delivery, roles, users, role and profile assignment, services, APIs, permissions, four client types, a token for a machine client, every security settings page, an IP rule, the signing keys page.

**Bad input:** a robot (`tools/fz.mjs`) opened 26 console forms and sent each one empty, only spaces, 5,000 letters, emoji with Arabic, Hebrew and Japanese, code (`<img onerror>`, SQL, templates), zero, and a NUL character with 1e5. 182 tries: no crash, no page wider than the screen, code never ran, one server error (bug 27).

**Extreme but valid input:** role, service, API, client and user with the longest allowed values, emoji, Arabic, Japanese and markup; saved once on a double click; the same name again is refused on the field.

**Deleting:** role, service (with its APIs), API, client and user: the button works only after the exact name is typed, Enter works, a second factor is asked for when due, the row is gone.

**Look and accessibility:** 74 console pages at 1440, 820 and 390 pixels, and at 1280 in the dark theme. 47 pages of the identity app at 1280, 820 and 390 pixels.

**A second company:** created, first owner invited, accepted, signed in; its console shows its own users, roles, clients and APIs and nothing else.

**One company against another:** as the owner of Globex, with a confirmed second factor, all 147 routes that take a record id and all 99 operator routes (`/admin/tenants/...`) were called with ids of Acme: every one refused, nothing returned, and a checksum of all of Acme's tables was the same before and after. Then 14 mixed requests (own role, client, user or service with Acme's permission, role, policy, API or provider): refused. Creating a company, rotating signing keys and attaching a policy with more rights than she holds: refused ("you cannot grant tenant:* because you do not hold it").

**Members:** add, promote, demote, remove (with an open session: signed out at once, sign-in says "Account is not active"), restore, hand over the ownership and back. An account made by an admin has to verify its email and choose its own password first.

**Invitations:** sent; the same address again, also in capitals, and an address that has an account: refused on the field. Withdrawn, expired, replaced by a newer one, already used: each link says that it cannot be used. Accepted: account, profile step, signed in.

**Lockout:** three wrong passwords, the right one refused, the email, unlocking by an administrator, signing in at once.

**Locking oneself out:** maintenance mode, a request limit of one an hour, IP rules against one's own address.

**A company switched off:** suspended and deactivated while its owner works: her page says "This tenant is unavailable", a visitor reads "Sign-in is unavailable", and after activation both sign in again (a suspension ends all sessions).

**A person without rights:** as Noah, 329 routes that need a permission: 318 refused, the rest are his own profile, devices and second factors. The console shows him the dashboard and "You don't have access" elsewhere.

**Backup-code recovery:** wrong code, wrong password, too many tries, a code typed in capitals with spaces, the same code again.

**Deleting the own account:** blank and wrong password, the second confirmation, the email, signing in meanwhile ("Account is not active"), cancelling with the link, the link a second time, signing in again. As the owner: refused.

**Signing out:** with three tabs open (two console, one account page) and the browser's back button afterwards: nothing of the account is shown again.

**Signing out from an app:** a registered return address (goes there, `state` kept), one that is not registered or only starts the same (signed out, stays on our page), a broken or changed token (refused, still signed in), a token of one app with the id of another (refused), no token (asks first; both buttons, also by keyboard), twice in a row, already signed out. The app's token stays valid until it runs out (15 minutes), as with other providers.

**Signing in on a device:** by link while signed out, by typing the code (empty, wrong, markup, emoji, lower case without the dash), approve, deny, the code a second time, asking too fast, another app asking for the result.

**Approving on another device:** unknown person, too long a message, a scope the app does not have, markup in the message, approve, the link a second time, somebody else's link, a link without its id.

**Registration flows:** names that are empty, too short, too long, with capitals, slashes or emoji, taken by another flow; every option on; the link copied and opened; switched off ("no longer valid") and on; edited; deleted by typing the name; an invitation through it. The sign-up with the link of another app, an unknown or an owner's flow, code in the link; every field empty, bad phone numbers, wrong and short codes, a double click, a name with accents, an address that exists.

**Sign-in providers:** the form of all eleven kinds; names, addresses that are no address, not https, code, internal or unknown, no secret, bad email domains; the connection test. Globex with Acme as its provider, so with a real provider: first sign-in (account made, consent, name filled in), again, an address that is taken, linking, connecting from the account page, disconnecting, "denied" at the provider, a made-up or used state, a provider switched off while somebody signs in. Not tested: Google, GitHub and the others themselves, and SAML.

**Text messages** (with the development log in the place of a phone): signing in with a number typed with spaces, with none, a short one, an unknown one (same answer, nothing sent), wrong, short and used codes; as second factor: setting up, signing in, confirming an action.

### Webhooks with a real receiver (2026-12-28)
A local HTTPS receiver, real deliveries. Works: signature matches the documented formula, secret rotation signs with the new secret, retries after 500 and after a server restart, untrusted certificate refused, private and metadata addresses refused, only chosen events arrive, turning an event off for the organization stops it and turning it on resumes it, double click on Replay sends one, off webhook gets nothing, limits for retries and timeout, delete asks for the address. Event routes: empty form, create, two routes.

### Workload identity with a real token issuer (2026-12-28)
A local OIDC issuer played the CI system. Accepted: a good token, one with several audiences, with and without `client_id`. Refused: other repository, other letter case, wrong audience, asking another audience or a scope that is not allowed, expired, no expiry, not valid yet, wrong key, `alg: none`, HS256 signed with the public key, unknown issuer, no subject, garbage, another client's id. Switching off the federation or the client, or removing the API from the client, stops it at once. Bad issuer addresses and too broad patterns are refused in the form.

### Email and SMS templates, email settings (2026-12-28)
Unclosed and unknown variables, empty parts, no link, script in the HTML (shown inert in the preview), long subject, line break in the subject, template switched off and on with a real password reset, SMS without its code, port and address limits, wrong host names.

### Themes (2026-12-28)
Links with other schemes, wrong colours, SVG with a script, a file that is not a picture, a picture that is too big, same name twice, change of the primary colour seen on the sign-in page, delete of the active theme.

### Monitoring (2026-12-28)
Sign-in log and audit log: list, filters, search by type, address and person, details, CSV and JSON export.

### Lists and navigation (2026-12-28)
Strange page, size, order and filter values in the address, very long search, SQL in the search, sorting on every column, hiding columns, page size, last page, back; Ctrl K with twelve terms; every entry of the Create menu.

### Erasure to the end (2026-12-28)
An erasure that was due ran on its own: every table was searched for the person's name and phone number and nothing was left. The person is gone from the user list and roles, their page says not found, log entries say "Erased", and the email address can be used again.

### An app that registers itself (2026-12-28)
Public, confidential and machine clients; empty, broken JSON, no redirect, http, script, fragment and wildcard addresses, password and implicit grants, unknown method, markup and 5,000 letters as a name, the same name again.

### Odd situations (2026-12-28)
Two tabs saving the same record (last one wins), a record deleted while it is edited or clicked in an old list, saving, opening pages and signing in without a connection and after it is back, a session ended elsewhere while typing (sign-in page, both apps), leaving a form by the menu, back button, feature search, Create menu and Cancel.

### The whole life of a company (2026-12-28)
Created (pending), owner invited and accepted (active), sees only the own company, cannot open the list of companies, deleted by the platform while the owner is typing: signed out, every address of it says that nothing is there, the old invitation is refused, all its users are off. The name is reserved for 30 days. After 30 days the purge ran: no row left in any table.

### SMS provider settings and very large numbers (2026-12-28)
Twilio, AWS SNS and Vonage: empty, letters as a number, only spaces, 300 and 5,000 characters, daily limits of -1, 1.5, nothing, 1e5, 0 and 99999999999, regions and sender names that are none, switching between them, the secret is never shown again. Huge, negative and broken numbers for every number an app, a connection and a list page takes.

### Bad input in the login app (2026-12-28)
14 forms (sign in, sign up, forgotten password, device code, profile, email, user name, password, settings, phone, text message and email codes, deleting the account), each with nothing, spaces, 5,000 letters, emoji with Arabic and Hebrew, markup with SQL, and a NUL character: no crash, no page wider than the screen, no server error, nothing ran.

The browser tests on GitHub found three faults in the fixes of rounds 65 and 69, before any release: Back right after a save, reloading page 2 of a list, and the panel with an app's secret. Fixed and tried by hand (`tools/scripts/reg2.mjs`).

### Bad input in the console's edit forms (2026-12-28)
18 edit pages (user, role, service, API, two apps, company, webhook, event route, workload identity, policy, registration flow, theme, email and SMS template and more), each with nothing, only spaces, 5,000 letters, emoji with Arabic and Hebrew, markup with SQL, zero and a NUL character: each wrong field is named and gets the focus, nothing was saved, no crash and no server error.

### Custom data (2026-12-28)
Keys and values that are missing, double, too long, with spaces, markup, emoji, dots, names of JavaScript itself, 40 fields, removing the last one; and data written through the API (numbers, true, objects, lists, null, other key styles) before another field is edited.

### Keyboard only (2026-12-28)
Every page of both apps with Tab: each stop has a name, a visible ring, is on the screen and not covered, and nothing traps the focus. 50 dialogs opened from menus and buttons with Enter: the focus goes in, stays in with Tab, Escape closes, and it returns to the button. Menus with the arrow keys. No id is used twice; every label and description points at something.

### Zoom (2026-12-28)
74 console pages and 27 of the login app at 200 % and 400 %: nothing wider than the screen, no text cut, no button out of its box.

## Not tested yet

Real text messages, real social sign-in providers, SAML with a commercial provider, a person who uses a screen reader, physical phones, other browsers than Chromium. The [test report](../../../releases/v0.2.1/test-report.md) gives the reason for each.

## Diary

| Time | What | Result |
|---|---|---|
| 21:10 to 22:47 | Setup, sign-in, account and console basics | Bugs 1 to 16 |
| 22:50 | 74 console pages at 1440 pixels | Bug 17 |
| 23:06 | 74 console pages at 390 pixels | Bug 18 |
| 23:15 | Load test with 1,000,000 users, old and new code on the same day: runs 52120566208 (old, f6740a68) and 52120574418 (new, 15d9876d) | New passed (token p95 5 ms), old failed its limits (152 ms). The failures before were a slow test machine, not our code |
| 23:20 | CI of 34073daa (run 52125225496) read | Bugs 20 and 21; three browser tests expected the old behaviour and were corrected; two functions were too long and now share `sms.SendOTP` |
| 23:36 | 74 console pages at 820 pixels | Bug 22 |
| 23:44 | 74 console pages in the dark theme | Small grey text too faint on three pages (signing keys, settings, tenant details), being fixed |
| 23:50 | Identity app, 47 addresses, first run | Stopped by the server's rate limit. Looking into it gave bug 23 |
| 00:05 | Dark theme: the faint text | Bug 24 |
| 00:20 | Identity app, 47 addresses in three widths, twice | Bug 25. No request was refused by the rate limit this time (bug 23 confirmed fixed) |
| 00:40 | 26 console forms, 7 kinds of bad input each | Bugs 26 to 28 |
| 01:25 | Longest values, duplicates, double clicks, deletes | Bugs 29 and 30 |
| 01:37 | Second company: created, owner invited and signed in | Bugs 31 to 33 |
| 01:58 | One company against another, a person without rights | Isolation held everywhere. Bug 34 found on the way |
| 02:28 | CI run 52146023028 read: 4 lint findings (fixed in 81161408), 3 browser tests | Two tests expected the invite dialog before TEN-031, one showed bug 35 |
| 03:07 | Members, admins, ownership, a company switched off | Bugs 36 to 39 |
| 03:42 | Company settings: maintenance, request limit, IP rules, each used to lock oneself out | Bugs 40 to 42. CI of ba67ce5a (run 52152514621): all browser tests passed, one lint entry to drop (done in 20639d0a) |
| 04:02 | Invitations and lockout | Bugs 43 to 45 |
| 04:35 | Recovery with a backup code, deleting the own account, signing out with several tabs | Bugs 46 to 48. CI of f86181b1 (run 52166637745): one coverage limit in the identity app missed by half a percent, test added |
| 05:15 | Signing out from an app, signing in on a device, approving on another device | Bugs 49 and 50. Security policy now names GitHub private reporting (own pull request #246, wanted on main at once) |
| 06:00 | Registration flows, from the console to the finished account | Bugs 51 and 52. Pull request #246 merged: the security policy on `main` names GitHub private reporting |
| 07:00 | Sign-in providers, with Acme as the provider of Globex | Bugs 53 to 55 |
| 07:20 | Text messages | Bugs 56 and 57 |
| 07:20 | Policies form, webhooks end to end, event routes, event types | 3 bugs (58–60), one High; CI also caught that my AUN-038 change closed the backup codes window right after enrolment: fixed, with a test |
| 08:00 | Workload identity end to end | 1 bug (61), no hole in the token exchange |
| 09:00 | Templates and email settings | 1 bug (62, High) |
| 10:00 | Themes | 1 bug (63) |
| 10:45 | Monitoring and audit log | 1 bug (64, High) |
| 11:30 | Lists, feature search, Create menu | 1 bug (65, High) |
| 09:05 | Erasure to the end, apps that register themselves, read-only role | 2 bugs (67, 68) |
| 09:30 | Odd situations in both apps | 1 bug (69) |
| 09:50 | The whole life of a company | 1 bug (70) |
| 10:10 | SMS settings, very large numbers, pop-up messages | 3 bugs (71 to 73) |
| 10:40 | Bad input in the login app; faults found by the tests on GitHub | 1 bug (74), 3 faults in new code fixed |
| 11:20 | Edit forms of the console, custom data | 1 bug (75, High) |
| 12:00 | Keyboard only and zoom, both apps | 1 bug (76) |
| 13:20 | Light theme on all pages; records that do not load; saving half-loaded records | Bugs 77 and 78 found, fixed and repeated |
| 14:20 | Final pass started: self-checking scripts on an empty database (`tools/final`), parts 1 to 4 | Bug 79 found, fixed and repeated; 86 of 88 cases pass, two checks to correct |
| 19:10 | Final pass, keyboard part | Bug 80 found and fixed; the date fields are fine (the calendar icon has its own ring) |
| 19:20 | Upgrade: v0.2.0 with data, then this build, then v0.2.0 again on the changed database (`tools/final/up3.sh`) | Works in both directions. Only the phone numbers changed, as intended |
| 19:30 | Packages updated: Go 1.27, 46 Go packages, all web packages and GitHub actions | Two faults of the update found by the tests and fixed before they reached a release (PLT-070, PLT-071) |
| 20:55 | Final pass on the final build, parts 1 to 7 | All 177 scenarios pass |
| 21:20 | GitHub scan findings, tools for Go 1.27, OpenID conformance on 801d560c (run 52294261708) | CodeQL passes, conformance passes with the 5 known exceptions |
