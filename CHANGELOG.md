# Changelog

All notable changes to maintainerd-auth will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.4] — 2026-12-31

A security patch. Six issues found by a self-audit of the current features are fixed, each with a regression test that attacks the server and checks the hole is shut. No new feature and no database change. How this release was tested: [test report](docs/releases/v0.2.4/test-report.md). The findings and the scanners: [security report](docs/releases/v0.2.4/security-report.md).

### Security

- **Online guessing is metered before each guess, not after** (AUN-041). A burst of passwords or second-factor codes sent at once was counted after each was checked, so many were compared against the same old count before the lockout caught up. A guess now takes one of the remaining places before it is checked, so the limit holds however many arrive together
- **Single-use tokens are marked used in one step** (OAU-053). DPoP proofs, client assertions and back-channel logout tokens were checked then set, so the same token sent many times at once could be accepted more than once. Marking is now one set-if-absent (`ClaimJTI`), so a token is accepted exactly once
- **CIBA needs a client that can authenticate, and caps approval mail** (OAU-054). Back-channel sign-in accepted a public client with no secret and did not cap unanswered prompts, so its client id could be used to mail your users and probe which addresses exist. It now requires a secret or signing key and sends at most three unanswered prompts to a person; an inactive account is not mailed
- **Upstream sign-in tokens are kept single-use by their claims, not their text** (IDP-113). A token from Google, GitHub or another provider could be re-encoded — a spare byte, different base64 padding — and replayed as a new token. Single-use is now keyed on the verified claims, so a re-encoding is refused
- **A JOSE `crit` header is honoured** (OAU-055). Our token, client-assertion and DPoP checks ignored the `crit` header, which lists extensions the reader must understand. A token that carries one we do not implement is now refused
- **Emailed links are revoked on a credential change** (AUN-042). A password-reset or sign-in link left in an old mailbox still worked after the email address or password changed. Such links are now revoked when the address or the password changes
- A DPoP proof signed with an RSA key shorter than 2048 bits is refused, as RFC 7518 requires (OAU-055)
- A daily CVE watch warns when a newly published vulnerability touches a package this product uses

## [0.2.3] — 2026-12-30

How this release was tested: [test report](docs/releases/v0.2.3/test-report.md). What the scanners found: [security report](docs/releases/v0.2.3/security-report.md).

### Added

- **An email about a new device** (AUN-040). When somebody signs in to an account from a browser and system it was not used on before, the account holder gets an email with the browser, the system and the address. The switch "New Device Notification" said so, but only wrote to the log
- **`auth reencrypt`** (PLT-074) seals every stored secret and signing key under the current `APP_ENCRYPTION_KEY`, so an old key can be removed completely. [How to replace the key](docs/operations/operator-runbook.md#replacing-the-encryption-key)

### Changed

- **One size for the same thing on every page** (UIX-391): the text of tabs, page titles and the titles of cards. Tabs on Security have shorter names
- A new device is a browser on a system. Before, a new address or an update of the browser counted as one too, so the sign-in log had an entry for a phone almost every day (AUN-040)
- `@maintainerd/maintainerd-ui` 0.4.1

### Fixed

- Names in tables are complete where there is room, and take a second line on a phone. The hint in a search box fits (UIX-391)
- An iPhone no longer zooms in on a field (UIX-391)
- The page of a user in a window of about 1060 pixels no longer breaks "Password" into single letters (UIX-391)
- A sign-in with a second factor, by an emailed link or after a forced password change is now also checked for a new device and a different location (AUN-040)
- **The API file** `docs/openapi.yaml` lists the fields that the server reads. 18 of 22 request types differed, among them the password reset, SMS sign-in, applications, sign-in providers and webhooks (HYG-008)

## [0.2.2] — 2026-12-30

### Added

- **New look** (UIX-374 to UIX-385): the console, the sign-in pages and the account pages have one look, from `@maintainerd/maintainerd-ui` 0.4.0. Every detail page shows what it is for: an application has the values to paste into your app beside its credentials, a user with who it is, a role with what it can do, a log with sentences
- **Step by step** (UIX-389): a new application, identity provider and tenant is made in a few steps with the safe settings filled in. Their edit pages keep every setting on one page
- **Every picture can be yours** (UIX-386): logo, logo on dark backgrounds, tab icon, sign-in picture and user card, uploaded or by link, beside a live preview. An application has a logo of its own. New endpoints `POST /branding/images`, `GET /public/branding/images/{image_id}` and `PUT /clients/{client_uuid}/logo`
- **Emails in your look** (UIX-388): logo and colour come from the active theme, and a template can use the company name

### Changed

- **Themes hold only what they change** (UIX-387). Updating takes the values nobody changed out of saved themes, so they get the new look and later ones. Colours that someone chose stay.
- **Messages** appear at the bottom left, so they no longer cover the button that saves (UIX-389)
- **Permissions** are managed on the page of their API (UIX-376). The old address leads there
- **Packages**: `golang.org/x/crypto` 0.62.0 and i18next 27.2.16, whose fixes keep a value from adding a placeholder to a translated text; the test tools are up to date

### Fixed

- Our SAML metadata is there as soon as the provider is created, since most identity providers ask for it first (IDP-059)
- Changing a saved identity provider to one without an issuer, such as GitHub, no longer blocks the save with an error nobody could see (UIX-389)
- The windows that give a role to a user or a registration flow find every role, not only the first 100 (UIX-381)
- The page of a theme fits a phone, an API without permissions is no longer said to have them all added, and "Try it on the sign-in page" of a new identity provider opens the page that has its button (UIX-390)
- **A closed account is closed everywhere (OAU-052).** After an account was suspended, deactivated or deleted, introspection still called the access token of a device or email-approved sign-in active until it expired, and token exchange still accepted a closed account's or signed-out session's token. Both now refuse at once
- Apps with a back-channel logout address are also told when an account is deleted, and a sign-in code of a deleted account answers `invalid_grant`, not a server error (OAU-052)
- Introspection recognises a token that a service uses on behalf of a user who signed up themselves (OAU-052)

## [0.2.1] — 2026-12-28

How this release was tested: [test report](docs/releases/v0.2.1/test-report.md). What the scanners found: [security report](docs/releases/v0.2.1/security-report.md).

### Changed

- **Go 1.27** and every Go package, web package and GitHub action up to date; no known vulnerability is left in the tools that build and test the product either
- **Passkeys and IP addresses** (PLT-071): browsers offer passkeys only under a domain name or `localhost`. A server that is reached by an IP address or a bare host name starts with passkeys off and says so in the log
- **Release documents** (PLT-072): a release cannot be published without its notes, a test report and a security report, linked from each other and from SECURITY.md. The test cases are one list that only grows, grouped by the release in which each first passed

### Fixed
- **Signing in works for an app on another domain than Maintainerd Auth (OAU-047).** The password
  was accepted and the user was sent back to the login page.
- One steady loading screen during sign-in, the same in both apps, instead of up to eight
  different ones (UIX-332).
- The console returns to the setup wizard when it was left before its last step, and a wrong setup
  token is explained on its field (UIX-333).
- An owner without a second factor can save sensitive settings: the dialog offers to set one up
  instead of freezing the form (UIX-335).
- The console signs in silently when you are already signed in. Its security header blocked that, so
  every visit waited five seconds (OAU-048).
- A sign-in that asks for an email verification code now also sends it (UIX-336).
- After completing a profile you return to the app you came from, also in a new tab (OAU-049).
- Error messages are red under every theme and worded for people (UIX-334).
- The first click on Save is no longer lost when the last field is wrong (UIX-338).
- A wrong current password or code is sent, and counted, once (AUN-031).
- "Code sent" is no longer shown when the message could not be sent, and a phone number needs its
  country code (AUN-033).
- An app's display name may be short, and two switches that did nothing are gone (UIX-339).
- The dashboard links only to pages your role can open (UIX-337).
- Trusted devices, consents and connected apps show the right time when the server does not run in
  UTC (PLT-062).
- Each second factor has one control in the MFA settings instead of two (UIX-339).
- The open tab is always in view on narrow windows (UIX-340).
- Browser tabs are named after their page, the help links work, and screen readers get a cleaner
  page structure (UIX-341).
- The console's lists and forms fit a phone (UIX-342).
- Sections of a console page are headings a screen reader can list (UIX-343).
- The console no longer goes round between the setup wizard and the start page when setup has an admin
  but was not marked complete (UIX-344).
- `setup.sh` recovers when it is run again after port 80 or 443 was in use (PLT-063).
- The console's lists fit a tablet, where the menu now starts closed, and phones have the page search
  (UIX-345).
- People behind one internet address no longer lock each other out of signing in: only failed attempts
  count per address. New settings `PUBLIC_RATE_PER_MINUTE`, `AUTH_FAIL_RATE_PER_MINUTE` and
  `AUTH_RATE_PER_MINUTE` (PLT-064).
- Small text and icons of list cards follow the theme, so they can be read on a dark one (UIX-346).
- The account pages fit a phone, Enter sends the second-factor, phone, invitation and confirmation forms,
  the security page shows the username and links to the phone number, and the sign-out page says that you
  are signed out (UIX-347).
- **SMS through Vonage and Amazon SNS works.** Neither got the credentials that were saved. SNS has a region
  field, a message that Vonage refuses is reported, and settings that can never send are refused (PLT-065).
  This adds a column to `sms_config` (migration 084).
- The "Test mode" switch of email and SMS delivery is gone: it never held a message back (PLT-065).
- Text with a NUL character is refused with a reason instead of a server error (PLT-066).
- Settings forms ask for whole numbers, and a refused form puts the focus on its first error (UIX-348).
- Lists start with the newest record, the user list shows emails, and a taken name is worded clearly
  (UIX-349).
- Long names, identifiers and emails wrap instead of widening the page (UIX-350).
- The quickstart serves further tenants on their own addresses (PLT-067).
- The console can invite the first owner of a new tenant, whose link now opens the sign-up form instead
  of "Sign-in is unavailable"; the member search covers every page (TEN-031).
- A second factor that the tenant does not allow no longer blocks its owner from
  setting up one that it does. Invited owners of new tenants could not do any
  important action. A factor that cannot be read now refuses the sign-in instead
  of skipping the second step (AUN-034).
- After a refused save the cursor moves to the first error at once, and never while somebody is already
  correcting another field (UIX-352).
- "Add Member" lists the tenant's own users in the tenant's own console, instead of saying that everybody
  is a member already (TEN-032).
- **An administrator could remove the second factor of the tenant's owner**, or of an account with more
  rights than their own. Both resets are refused now, like every other change to such an account; the
  operator runbook has the recovery steps (AUN-035).
- Menus and pages follow at once when somebody's rights change while they work (UIX-353).
- **Maintenance mode and a tight request limit locked the operators out** of the console they are switched
  off in. Signing in to the console works during both, for whoever may change these settings. Visitors see
  the maintenance message instead of "unable to connect to our servers", and "Try again" leads back (TEN-033).
- An IP rule that would block the address it is made from is refused (IDP-052).
- A sign-in stopped by a rate limit says so instead of showing the empty form again (UIX-354).
- "Notify User On Lockout" sends the email it promises, every lockout is in the event log, and the wait shown
  is what is left of the lock (AUN-036), in minutes instead of "1,799 seconds" (UIX-355).
- Overdue invitations read "Expired" at once and can be sent again (IDP-053).
- **The owner of a tenant could delete the own account**, which left the tenant without anybody to hand it on.
  The ownership has to be transferred first (IDP-054).
- After signing out in one tab, or everywhere, the other tabs of the account pages go to the sign-in page
  instead of showing the account. A list that could not be loaded says so, not "none found" (UIX-356).
- Backup codes are easier to copy from paper: two groups of five without look-alikes, and capitals, spaces and
  dashes do not matter. Existing codes keep working (AUN-037).
- **Approving a sign-in on another device works**: the email had no link to the request, so nobody could answer it.
  Migration 085 adds it to existing templates (OAU-050).
- A device code may be typed without its dash, and the approval and sign-out pages explain a refusal in plain words
  (UIX-357).
- **A registration flow or an invitation can hand out the tenant's own roles.** It refused every role that its
  author does not hold, also for the owner (IAM-047).
- **The phone number that a sign-up requires is kept** once the email is verified, and numbers are stored in one
  form, so the spelling with spaces is the same number. Migration 086 rewrites existing ones (IDP-055).
- **Connecting a sign-in provider to an existing account works**, from the account page (IDP-057) and when the
  address is found to be taken during sign-in (IDP-056). The first never worked on any installation. No second
  callback address is needed at the provider.
- Providers go by the name you gave them, the first sign-in with one fills in the person's name, and disconnecting
  an account asks first (UIX-358).
- Backup codes are there for every second factor, not only for the authenticator app (AUN-038).
- Signing in by text message explains a wrong number and lets you correct it (UIX-359).
- A webhook receiver that redirects no longer loses the event while the delivery looks fine: redirects are not followed and count as a failure (PLT-068)
- The webhook delivery list says why a delivery failed, a switched-off webhook gets no replays, and quarantined webhooks explain themselves (UIX-360)
- A policy resource with a space, which could never match, is refused (IAM-048)
- Form errors no longer show internal field names, and workload identity names the real conflict, the client its tokens act as and the permissions they carry (UIX-361)
- Email and SMS templates that lack their link or code, or use an unknown variable, are refused, and so is a mail host that is not a host name (PLT-069)
- A new primary colour in a theme also reaches the buttons, and a value that is not a colour is refused (UIX-362)
- The sign-in log and its export say who it was, can be searched by email, and the CSV no longer runs formulas in a spreadsheet; the audit log starts with the newest entry (DAT-031)
- A search or filter from a later page of a list starts at page 1 again, `%` and `_` are searched for as typed, and Ctrl K finds every page (UIX-363)
- An erasure an administrator scheduled is shown on the user's page with its date and can be cancelled until it starts (IDP-058)
- **Registering an app through the API follows the standard (RFC 7591)** (OAU-051). `identity_provider_id` is no longer asked for, an app that uses only `client_credentials` needs no redirect address, refusals carry the standard error codes, and the answer includes `scope`. A redirect address with a wildcard host is refused, also in the console: it could never match
- A read-only role no longer sees buttons on a user's tabs and on webhook deliveries that the server would refuse (UIX-364)
- **Losing the connection says so** (UIX-365). A list no longer looks empty and a save no longer spins forever; what you typed stays, and pages load again when the connection is back
- Leaving a form with unsaved text by the menu, the feature search or the browser's back button asks first, like Cancel does (UIX-365)
- **An address that belongs to no organization says so** instead of "Service unavailable", and the people of a deleted organization are signed out properly (MTN-025). The delete dialog now says that the data is erased after 30 days and the name is reserved until then
- **An app's token and session lifetimes are checked** (TEN-034): whole seconds, at most 30 days for access tokens and one year for the others. A value that could not be used was dropped with a "saved", and a very large one was a server error
- Pop-up messages follow the design and the dark theme (UIX-366)
- The SMS settings report every missing field at once, forget the old provider's account and explain that 0 means no daily limit (UIX-367)
- The login app says what is wrong with a field instead of "Validation failed" (UIX-368)
- **Editing a user no longer rewrites their custom data** (UIX-369). Numbers, true/false and objects set through the API became text with every save in the console, which also broke the `address` claim. Users with a key like `employee_id` can be edited, the last field can be removed, and unfinished fields are reported instead of dropped
- **Keyboard and zoom** (UIX-370): "Skip to content" is the first Tab stop in both apps, a focused tab is visible, and the layouts hold at 400 % zoom. On the token settings a click on an access-token claim's label changed the ID-token claim of the same name; no longer
- Editing an app or a sign-up flow never erases settings that did not load: the form opens only with the whole record (UIX-372).
- An edit form says when the server is down or access is refused, instead of "not found", and a failure is reported once (UIX-371).
- The second factor works for a person who came from an app earlier in the same tab; it was refused before (AUN-039).
- **Keyboard** (UIX-373): a focused row in the lists to pick roles and addresses has the same blue ring as every other control
- Invitation emails name the organization (`{{.Organization}}`, new tenants only; existing templates are
  kept), and the profile step no longer demands a gender (UIX-351).

### Changed
- A tenant member with the role **Admin** administers the tenant: the membership brings the `super-admin`
  role and loses it again. Before, an invited admin saw an empty console. Only the owner, or the platform
  operator from the root console, makes admins. Existing admins are left as they are: set them to Member
  and back to Admin to give them the rights (MTN-024).

### Added
- The session list marks the browser you are using (AUN-032).

## [0.2.0] — 2026-12-27

The summary by area of everything since 0.1.0 is in the
[v0.2.0 release notes](docs/releases/v0.2.0.md); each closed ticket is in the
[backlog](docs/planning/backlog/README.md). Below are the details an upgrade needs.

### Upgrade notes — BREAKING
- **v0.1.0 → v0.2.0 requires a fresh database.** Migrations were edited in place
  after v0.1.0 under the pre-release create-only policy, so a v0.1.0 schema cannot be
  upgraded. v0.2.0 refuses to start on one ("v0.2.0 requires a fresh database"). See
  [Upgrading from v0.1.0 to v0.2.0](docs/operations/operator-runbook.md#upgrading-from-v010-to-v020).
- **Migrations are frozen from v0.2.0** and forward-only after it.

### Security
- **PostgreSQL driver `pgx` 5.10.0 → 5.14.1.** Fixes CVE-2026-160082: with
  `sslmode=verify-ca` and no root certificate, the driver accepted any publicly trusted
  certificate without checking the host name. `verify-full`, which the guides recommend, was
  not affected. The update also fixes flaws in features this server does not use (the
  simple protocol, `CopyFrom`).
- **gRPC 1.83.2 → 1.84.1** (GHSA-c8wq-grc8-qgrw, memory exhaustion). The gRPC port is off
  unless you turn it on.

### Added
- **Importable gRPC stubs (ECO-040).** The generated Go code moved from
  `internal/platform/gen` to the nested module `github.com/maintainerd/maintainerd-auth/api`
  (`api/gen/maintainerd/auth/v1`, package `authv1`), tagged `api/vX.Y.Z` with each
  release. The protos are consumable as a buf module through the git input
  `https://github.com/maintainerd/maintainerd-auth.git#tag=vX.Y.Z,subdir=proto`. Every
  proto's `go_package` changed accordingly; the wire and JSON contract did not.
- **Migration checksum guard.** `schema_migrations` records a SHA-256 of each applied
  migration's SQL, and every boot checks the table against the build before applying
  anything: a changed checksum, a missing one, or a version the build does not know stops
  startup with the migration named. `MIGRATIONS_VALIDATE` (`strict` by default, or the
  dangerous `warn`) controls it.
- **`AuthorizationService.GetMyPolicyBundle` (IAM-031).** The calling service's policy
  bundle on the runtime gRPC surface, so an instance with `GRPC_ENABLED` and no control
  plane serves local evaluation next to the PDP.

- **Authorization codes bound to a DPoP key (RFC 9449 §10).** `dpop_jkt` on
  `/oauth/authorize` and `/oauth/par`, or a DPoP proof on `/oauth/par`; such a code is
  redeemed only with a proof signed by that key.

### Changed
- Pull requests scan the Docker image for known vulnerabilities, as a release does.
- **One-file local setup from Docker Hub.** `examples/quickstart/setup.sh` is the only file to
  download: it fetches the rest, creates keys and a certificate, adds the hostnames, pulls
  `xreyc/maintainerd-auth` and starts it. `--no-start` only prepares. The guides no longer ask
  users to clone or build.
- A client registered with `dpop_required` that sends no DPoP proof to the token endpoint
  gets `invalid_dpop_proof` instead of `use_dpop_nonce`; the `DPoP-Nonce` header is still
  there for the retry. A proof whose `jwk` contains a private key, or whose `htm` differs
  from the method in case, is refused, and so is a request with more than one `DPoP`
  header. An `htu` that spells out the default port is accepted.

### Fixed
- Correcting a form closes the error message on screen, which could cover the submit button (UIX-331).
- **Your own email works as your username (IDP-051).** Somebody else's email is refused, also
  by the database (migration 083), and an identifier with an `@` always signs in the owner of
  that email. Usernames may also contain `+ ! # $ ^ ~`.
- **Readable delete buttons (UIX-328).** Solid red buttons in both apps showed their label in the
  same red as the button.
- **Search shortcut hint (UIX-329).** It blends into the search box and reads `Ctrl K` outside
  Apple devices.
- **Lighter borders (UIX-327).** Inputs and outlined buttons have their light border back; the
  darker one stays for people who ask their system for more contrast. The top navigation no
  longer shows the tenant's name.
- **Editing a user no longer undoes a suspension (IAM-046).** `PUT /users/{id}` leaves the
  status alone when it is not sent, and the console sends it only when it was changed.
- **Requests at the same moment.** One invitation is sent, not several (IDP-050); deleting a
  record that is already gone answers 404, not 500; two themes cannot share a name (PLT-060).
- **Personal data in logs (PLT-057).** Failed and slow database statements go to the
  server's JSON log with placeholders; they were printed as plain text with their values.
- **An application's own branding (PLT-058)** shows on the hosted pages, through every step.
- **Webhook retries (PLT-059).** An endpoint gets every retry it is configured for, and
  `X-Maintainerd-Attempt` starts at 1. Events carry `request_id`. A daily SMS limit of 0
  is stored as 0.
- **Sign-up links to an app with closed sign-up (UIX-326)** keep the app's request.
- A super-admin can grant the permissions of the tenant's own APIs. Nobody could: a permission
  created after setup was held by no one, and an admin may grant only what they hold.
- **Logs:** rate limits, lockouts, breach checks, security events and tenant setup carry the trace of their
  request (ARC-008). An MFA code entered while token revocation cannot be read answers a 5xx, not "invalid".
- **A burst of admin writes no longer freezes the server (PLT-056).** With the default pool of 25
  connections, 60 writes at once could leave every request, `/readyz` included, waiting for a connection.
- **Security: required MFA holds when a tenant's settings cannot be read (PLT-055).** Sign-in fell back to
  "MFA optional", so a password alone was enough. Sign-in, sign-up and password changes answer a 5xx now.
- **Revoke and logout no longer answer success when they failed (OAU-046).** `/oauth/revoke`,
  `/oauth/end_session`, back-channel logout and "sign out everywhere" answer an error, and can be tried again.
- **A short database outage no longer signs users out (PLT-054).** Refresh answers a 5xx (`server_error` for
  OAuth clients) and keeps the cookies, where it answered 401 or `invalid_grant`. A lookup that fails is a
  500, not a 404. A token whose revocation cannot be read is refused with 503.
- **Client key rotation (OAU-045).** With `private_key_jwt` and a `jwks_uri`, a client can sign with a
  new key right after publishing it. It was refused for up to five minutes.
- **Admin changes to a user's profiles, trusted devices and consents (IDP-049)** follow the same rule as
  the other admin changes: 403 for a user the admin may not manage. gRPC `SetDefaultUserProfile` now
  moves the default (it answered success and changed nothing).
- **Links in plain-text emails (PLT-024).** The password-reset, magic-link and invite links in the
  plain-text part of the email were HTML-escaped and refused when opened. Invitation emails now show
  the tenant's logo, and no email shows a broken image when no logo is set.
- `GET /openapi.json` answered 500 because the spec had duplicate keys.
- `PUT /users/{id}/force-password-change` answered 404 for every user, so the console action did
  nothing.
- Thirteen kinds of security event were never stored because they named no tenant, among them
  account lockouts, admin MFA resets, logouts and withdrawn consents. The dashboard's lockout
  count was therefore always 0.
- The management audit row now commits with the change it records, for every audited write. IP
  restriction rules record the rule before and after; linking an identity through a provider
  redirect appears in the tenant's audit log.
- The console's "Log out" could sign the user straight back in when a request was still running.
- Activating a branding and resetting a user's MFA are all-or-nothing: a failure halfway no longer
  leaves the tenant without an active branding or the user with some of their factors.

### Deprecated
- **`ServiceService.GetMyPolicyBundle` (IAM-031).** Use
  `AuthorizationService.GetMyPolicyBundle`; the answer is the same. The old RPC is served
  only with the control plane and is removed in the release after v0.2.0.

## [0.1.0] — pre-release (moving until public launch)

> A single moving pre-release during testing — the `v0.1.0` tag is re-pointed and
> Docker Hub's `0.1.0` + `latest` are rebuilt on each update, until it is locked as
> the public v0.1.0 at launch. Newest changes first.

### Supply chain / hardening (OpenSSF Scorecard)
- **Signed releases** — release artifacts are now signed with **cosign keyless**
  (Sigstore/Fulcio/Rekor): a registry signature over the image, plus a detached
  signature + certificate over the SBOM attached to the GitHub Release.
- **Fuzzing** — added Go native fuzz tests over the untrusted-input parsers (tenant-host
  resolver, email/phone validators, WebAuthn RP-ID derivation, log sanitizer).
- **Branch protection** on `main` (force-push + deletion blocked, linear history).

### Security — logging
- Sanitize the refresh-token `jti` (CR/LF stripped) before it is logged on rotation
  error paths, closing a log-injection sink (CWE-117 / CodeQL `go/log-injection`): the
  jti can originate from an unverified token in the reuse-detection path.

### Fixed — frequent logout from refresh-token rotation
- **A benign concurrent refresh no longer signs the user out.** Refresh-token reuse
  detection revoked the entire session family on *any* duplicate refresh, and the
  `refresh_token_reuse_interval_seconds` "grace window" only changed the error text —
  the family was revoked regardless. So two tabs, a retry, or parallel requests racing
  on the shared cookie tore down the whole session, causing repeated logouts during
  active use.
- Implemented **idempotent rotation** (OAuth 2.0 Security BCP, RFC 9700 §4.14.2): the
  first request to consume a refresh token caches the exact token set it minted for the
  reuse-interval window; an in-window duplicate of that token now gets the **same** set
  back (a normal 200) instead of a family-revoking 401. Because the same set is returned
  rather than an independent one, an in-window replay of a stolen token cannot fork a
  separate session, and reuse **outside** the window still revokes the family
  (RFC 6819 §5.2.1.1). The overlap window is driven entirely by the existing
  `refresh_token_reuse_interval_seconds` security setting (0 = strict single-use).
- **No change to token lifetimes or session limits.** Access-token TTL, refresh-token
  TTL, idle timeout, absolute timeout, and the rotation flag remain sourced from the
  security settings (global + per-tenant + per-client) and are untouched.

### Fixed — WebAuthn on tenant subdomains
- **Passkeys now work for every regular tenant.** WebAuthn origin validation used a
  static `RPOrigins` list (the system surfaces only), so registering/authenticating a
  passkey from a tenant subdomain (`{tenant}.console.auth…` / `{tenant}.identity.auth…`)
  failed with "Error validating origin". go-webauthn matches origins exactly (no
  wildcards), and tenant origins are open-ended, so a static list can't cover them.
- The RP ID stays constant (a registrable suffix such as `auth.maintainerd.dev` that
  covers every surface and tenant). At the Finish step the verifier is now built
  per-request from the ceremony's own (signed) origin, and that origin is accepted
  **only** when its host is the RP ID or a subdomain of it — so only pages served under
  our own domain are ever honored, and suffix-confusion lookalikes are refused. The
  origin is cryptographically bound to the ceremony and the challenge is single-use, so
  this is the standard spec-compliant pattern for a multi-tenant subdomain RP, not a
  relaxation of validation.

### Changed — email delivery
- **Email delivery is now SMTP-only.** Removed the API-based providers (Amazon SES,
  SendGrid, Mailgun, Postmark, Resend). Their credentials were never persisted — the
  `email_config` table has no `api_key`/`domain`/`region` columns and the config
  service never accepted them — so those providers could never actually send. Every
  provider is now reached through its SMTP relay instead, which is the standard
  self-hosted IAM approach (e.g. Keycloak is SMTP-only). The email config form,
  request validation, and the `email_config` provider CHECK constraint now accept
  `smtp` only. Existing non-smtp rows should be reconfigured as SMTP.

### Security — clients
- **Closed an unauthenticated token-minting path.** `token_endpoint_auth_method`
  `none` means "presents no credential" and is now refused for anything other than
  a public (spa/mobile) client, at both the token endpoint and the registry.
  Previously a confidential or m2m client could be configured with `none`, and
  since `client_id` is public, anyone could mint that client's tokens and receive
  its resolved permissions. The existing client_credentials tests encoded the
  vulnerable behaviour and were corrected to a confidential client with a secret.
- Added a cross-field validity matrix for clients (`ValidateClientOAuthMatrix`):
  `client_credentials` requires client authentication and is refused for public
  clients, `authorization_code` is refused for m2m, secret-based auth methods are
  refused for public clients and require a secret to exist, and the mTLS methods
  are refused until certificate binding is implemented.
- Public clients (spa/mobile) are no longer issued a client secret, and default to
  `none` rather than inheriting the column default `client_secret_basic`.
- **`is_system` clients are now immutable.** Update, delete and secret rotation
  previously guarded only `is_default`; the seeded `auth-identity` client is
  `is_system` without being `is_default`, so it could be renamed, deactivated or
  deleted — which breaks the tenant's hosted login UI, resolved by name.
- **The default identity-provider invariant is now enforced, not just seeded.**
  The built-in provider connection cannot be disabled or demoted, no connection
  change may leave a client with zero enabled providers, and the built-in check
  fails CLOSED when the provider cannot be resolved (it previously skipped the
  guard whenever the relation was not preloaded). Losing that connection silently
  disabled password sign-in and self-registration.
- Dynamic Client Registration (`POST /oauth/register`) is disabled and removed from
  the discovery document. It was unauthenticated, resolved every registration into
  the system tenant, and accepted arbitrary grant types with
  `token_endpoint_auth_method=none`. It never worked (it wrote a `client_type` that
  violates the CHECK constraint), so nothing regresses.
- Secret rotation now rejects a grace period over 168 hours; it was unbounded, so a
  compromised secret could be kept valid indefinitely.

### Fixed — clients
- `RequireConsent`, `AllowRegistration` and `ClientIdentityProvider.Enabled` are
  now pointers. As non-pointer bools with a `default:` tag, GORM omitted the zero
  value on INSERT and the DB default won: an explicit `false` did not persist. The
  seeded console and identity clients therefore got `require_consent = TRUE` on a
  fresh install and `false` on re-seed, and a client created with
  `allow_registration: false` had self-registration silently enabled.
- The client seeder's re-provision path wrote `require_pkce = NULL` into a NOT NULL
  column (it saved a literal struct, so `Save` wrote every field including nils),
  aborting re-seeding; it now updates the loaded row.
- 11 mutating client endpoints dereferenced a possibly-nil user before checking it,
  panicking when no user was in context. They now return 401.
- Deleting a client left its children live: `clients` is soft-deleted, so the FK
  cascade never fired. URIs and identity-provider connections stayed active, and
  APIs, permissions and roles — which have no `deleted_at` — became permanent
  orphans that still resolved permissions for the deleted client.
- `?sort_by=` on clients accepted any column from the global allowlist, so sorting
  by e.g. `email` produced an undefined-column 500. Clients now has its own
  allowlist (`SanitizeOrderInPrefixed`).
- The connection-update DTO now carries omitted-means-unchanged semantics. Its
  fields were non-pointers, so the console's partial toggles silently rewrote what
  they did not mention — changing `enabled` alone cleared `is_default`, demoting
  the client's default identity provider.
- `client_type` is now required on create and update; an empty string passed the
  enum check and failed at the DB CHECK as a 500.
- `domain` is validated as a hostname or https URL and allowed the column's full
  253 characters. It becomes the token `iss` and is compared in the
  `private_key_jwt` audience check, so free text there is load-bearing.
- The client `config` blob is capped at 16KB; it was unbounded.

### Changed — clients
- `ClientResponseDTO` now exposes `identifier` — the actual OAuth `client_id` an
  application presents. It was absent, so an operator could not read the value
  their app needs. Note `client_id` in the JSON remains the management UUID.
- `ClientResponseDTO` now exposes the OAuth metadata the runtime enforces
  (`token_endpoint_auth_method`, `grant_types`, `response_types`, `allowed_scopes`,
  `require_consent`, `access_token_ttl`, `refresh_token_ttl`) so consumers stop
  reading the free-form config blob, which can hold values the server rejected.

### Added
- `GET /registration_context` (public, port 8081) returns what a signup form must
  collect for a client and optional registration flow: the effective
  `required_fields` and `verification_required`. Without it a flow requiring full
  name or phone was an unresolvable 400 — the hosted form never asked. It exposes
  nothing else; in particular it never reveals which roles a flow grants, since
  the flow name is guessable by design. Every resolution failure returns one
  identical 404. Deliberately NOT added to `/oauth/connections`: flow-derived
  fields were removed from that response so a flow can never change the login page.
- The hosted signup form now collects full name and phone when the resolved flow
  requires them, and shows a dedicated screen when a sign-up link is no longer
  valid instead of failing at submit.
- `TRUSTED_PROXY_CIDRS` / `TRUST_ALL_PROXIES` configure which peers may speak for
  the client via forwarding headers. Defaults to loopback + private ranges.

### Security
- **A public registration flow can no longer grant administrative access.** A
  non-invite flow may only attach roles whose every permission is `public:*` or
  `account:*:self`; anything on the management plane is refused with the offending
  permission named. Enforced when an admin attaches a role AND again at redemption,
  so a role that later gains an administrative permission stops being granted.
  This is the control that makes a readable, guessable flow name safe.
- Client IP is no longer taken from caller-supplied `X-Forwarded-For` unless the
  peer is a trusted proxy, and the list is walked right-to-left. Previously any
  caller could rotate one header per request and reset every per-IP rate limit,
  registration abuse counter and IP restriction app-wide.
- Redeem-time role grants are filtered in SQL to same-tenant, active, non-system
  roles. Cross-tenant isolation on the unauthenticated grant path was previously
  assumed from write-time checks rather than enforced at read time.
- `/register` no longer distinguishes an inactive registration flow from an unknown
  one. Status is the operator's kill switch for a published link, so a
  distinguishable response let whoever held a leaked link poll until it was
  re-enabled — and confirmed which flow names exist.
- Inactive roles can no longer be attached to a registration flow.
- Registration flows can no longer grant privileges the acting admin does not
  hold. Attaching a role to a flow now requires that the actor already possesses
  that role, and system roles can never be attached — closing a path where
  `registration-flow:update` conferred more power than `user:invite`.
- System registration flows (e.g. the seeded owner-onboarding flow, which grants
  `super-admin`) are now invite-only: they can no longer be redeemed from a
  self-service registration link, on either `/register` or
  `/oauth/authorize?screen_hint=signup`.
- Public registration-flow resolution is now scoped by tenant as well as client.
  A client match alone proved existence, not ownership.
- System registration flows are immutable through the admin API. Previously only
  delete was protected, so a system flow could be renamed, re-activated, or
  re-pointed at other roles.
- All registration-flow mutations now validate the acting user's tenant access at
  the service layer, and reject requests with no authenticated user (401) instead
  of proceeding with an unattributed audit entry.
- `/oauth/authorize` no longer distinguishes "unknown" from "inactive"
  registration flows, removing an unauthenticated existence oracle.

### Fixed
- Public registration silently ignored the `registration_flow` query parameter,
  so flow status, `required_fields` and automatic role assignment never applied
  on the self-service path. The parameter is now honored.
- A partial `PUT` on a registration flow no longer silently re-activates a
  disabled flow, disables email verification, or wipes `required_fields`.
  Omitted fields are left unchanged.
- Registration-flow name uniqueness is checked against the tenant, matching the
  `uq_registration_flows_tenant_name` index — a collision returns 409 instead of
  a driver-level 500.
- Deleting a registration flow now clears its role membership. The flow is
  soft-deleted, which does not fire the foreign-key cascade, so those rows
  previously outlived the parent.
- Invalid role UUIDs in a registration-flow request are rejected instead of
  silently dropped, which had produced partial role assignments.
- A unique-index violation now returns 409 instead of 500 across every table:
  GORM error translation is enabled and `ErrDuplicatedKey` is mapped at the
  transport layer. A service pre-check narrows the race but cannot close it.
- `?sort_by=identifier` on registration flows returned 500 after the column was
  removed. Sort allowlists can now be scoped per resource
  (`database.SanitizeOrderIn`) rather than sharing one union across every table.
- The identity app discarded every registration error message and showed a generic
  string, because the rejection is a plain object rather than an `Error`. Backend
  messages and status codes now reach the form.
- The hosted signup page's "Sign in" link forwarded `screen_hint=signup`, which
  bounced the user straight back to signup — an inescapable loop.
- `/oauth/connections` documented and accepted a `registration_flow` parameter it
  deliberately ignores; removed from the contract and from both callers.

### Changed
- **BREAKING** — a registration flow no longer has a separate `identifier`. The
  flow `name` is now the public selector in a registration link
  (`?registration_flow=<name>`), so it is validated as a slug (lowercase
  alphanumerics with single hyphens/underscores, e.g. `partner-signup`) and is
  unique per tenant. The `identifier` column, request field and response field
  are all gone. Note the consequence: renaming a flow changes its link, so any
  link an external app has already published stops resolving.
- The seeded owner-onboarding flow is renamed `system-onboarding-owner` (was
  `system:onboarding:owner`) to satisfy the slug rule.
- Registration-flow responses split into a lean list shape and a detail shape;
  the detail shape resolves the bound client to a name instead of a bare UUID.
- Registration-flow listing gained free-text `search` (name + description) and an
  `is_system` filter, and `status` now accepts multiple comma-separated values.
- Added a unique index on `(tenant_id, name)` for registration flows.

### Baseline — 2026-07-03

### Added
- Initial public release of Maintainerd Auth
- Full OAuth2 / OIDC provider (authorize, token, PKCE, refresh, revocation, introspection, device, CIBA, PAR, token-exchange)
- Multi-tenant architecture with strict tenant isolation
- IAM: services, APIs, roles, permissions, policies, service-to-service authorization
- Multi-factor authentication: TOTP, SMS, email OTP, WebAuthn/passkeys, backup codes
- Self-service MFA enrollment UI in hosted identity app
- Identity federation with OIDC upstream providers + JIT provisioning
- SMS passwordless login
- Client ↔ Identity Provider connection management
- Registration flows with customizable branding and callback URLs
- Invite-based registration with signed tokens
- Webhook endpoints with delivery history and replay
- Audit event logging (OWASP-compliant) with CSV/JSON export
- Branding: themes, logo upload, login layout customization
- Admin console: users, clients, providers, roles, permissions, webhooks, auth events
- Hosted identity UI: login, registration, MFA, OAuth consent, device/CIBA flows
- Docker images: multi-arch (amd64/arm64), non-root, HEALTHCHECK
- OpenTelemetry tracing and Prometheus metrics
- gRPC API alongside REST

### Security
- argon2id password hashing with per-user salt
- JWT algorithm pinning + JWKS key rotation
- CSRF protection on cookie-authenticated endpoints
- Account enumeration resistance
- Brute-force lockout and rate limiting
- CORS + secure cookie flags + HSTS guidance
- Signed webhook payloads with HMAC
- Container vulnerability scanning + SBOM in release pipeline
- DPoP-bound access/refresh tokens (RFC 9449)
- private_key_jwt + client_secret_jwt client auth (RFC 7523)
- Generic OAuth2 upstream connector for federation
- Recovery middleware with structured logging + stack traces
- Canonical Config struct with GetConfig() accessor
- model.Base embeddable struct for soft-delete + audit timestamps
- Redis TLS support (REDIS_TLS env or rediss:// scheme)
- SMS OTP rate limiting (per-phone + brute-force protection)
- AMR/ACR claims in ID tokens
- Build-info gauge with commit SHA + build date
- Consent revoke audit event
- PII redaction for Description + ErrorReason in audit payloads
- `/healthz`, `/readyz`, `/livez` endpoints with dependency status
- `.env.example` with all documented environment variables
- Gitleaks pre-commit hook
- CI: gosec security audit step
- GitLab provider constant

### Fixed
- Logout now revokes server-side sessions (was cookie-only)
- Per-client access token TTL now reflected in JWT exp claim
- Grant type enforcement for authorization_code and refresh_token in token exchange
- `offline_access` scope now required for refresh token issuance
- ID tokens now include Name, FirstName, LastName, Picture from user profile
- Scope-to-claim mapping + custom claim mappers now wired
- CSP: removed `'unsafe-inline'` from style-src
- HMAC_SECRET_KEY validated at boot (fail-fast)

### Changed
- Dockerfile: distroless static base image (UID 65532 as m9d user)
- README: all references updated from maintainerd/auth to maintainerd/maintainerd-auth
- CI test timeout increased to 600s for race detector

## [1.0.0] — 2026-06

Initial production release.

### Core Authentication
- Username/email + password login (internal + public)
- User registration with configurable signup flows
- Forgot/reset password with email delivery
- Email verification (6-digit OTP, 1h TTL)
- Magic link / passwordless login (15min, single-use)
- Invite flow with role pre-assignment
- Bootstrap/setup flow
- Force password change, account deletion (GDPR), data export (GDPR)
- SMS one-time code login, account recovery via backup codes

### OAuth 2.0 / OIDC
- Full OAuth 2.0 endpoints: token, authorize, revoke, introspect, userinfo
- OIDC Discovery + RFC 8414 Authorization Server Metadata
- Grants: authorization_code (PKCE), refresh_token (rotation), client_credentials, device_code, token-exchange
- CIBA (poll mode), Pushed Authorization Requests (PAR), Dynamic Client Registration
- Back-Channel Logout, RP-Initiated Logout

### Multi-Factor Authentication
- TOTP (RFC 6238), WebAuthn/FIDO2 passkeys
- Backup codes, step-up authentication
- Per-tenant MFA policy, admin reset flow

### Federation
- OIDC upstream connectors (Google, Microsoft, Apple, GitHub, GitLab)
- JIT provisioning, attribute mapping, home-realm discovery
- Identity linking/unlinking

### Tenancy & RBAC
- Multi-tenant isolation, tenant members, services, settings
- Roles, permissions, policies with middleware enforcement

### Security
- Bcrypt password hashing (cost ≥ 12), constant-time comparison
- Rate limiting on all auth endpoints, account lockout
- CORS, security headers, CSRF, HSTS, CSP
- Cookie security (Secure, SameSite, __Host- prefix)
- URI/redirect validation, body size limits, Content-Type enforcement
- Secret management: env, file, AWS, GCP, Azure, Vault

### Operations
- Structured JSON logging (slog) with PII redaction
- OpenTelemetry tracing + Prometheus metrics
- Audit logging (append-only, immutable, per-tenant)
- Pluggable email (SMTP, SES, SendGrid, Postmark, Mailgun, Resend)
- Pluggable SMS (Twilio, SNS, Vonage)
- Webhooks with HMAC-SHA256 + replay protection
- Graceful shutdown, health/readiness probes
