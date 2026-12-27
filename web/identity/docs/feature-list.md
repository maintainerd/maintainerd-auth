# Hosted login app — what it can do

Every screen of the hosted login app. What the server does behind each one is in the
[feature docs](../../../docs/features.md). Ideas and missing pieces are tickets in the
[backlog](../../../docs/planning/backlog/README.md).

The app takes its name, colours, logo and layout from the tenant's branding, or from the theme of
the application that sent the person.

| Area | Address | What people can do |
|---|---|---|
| Sign in | `/login` | Email and password or a connected provider, then a second factor (passkey, authenticator app, SMS, email or backup code) when required |
| Sign in without a password | `/magic-link`, `/sms-login` | A link by email or a code by SMS, when the tenant allows it |
| Sign up | `/register`, `/register/invite`, `/register/profile`, `/email-verification` | Create an account, accept an invitation, confirm the email address, add a profile |
| Get back in | `/forgot-password`, `/reset-password`, `/recovery` | Reset a password, use a backup code |
| Link an account | `/account-link` | Confirm that a Google or SAML sign-in belongs to an existing account |
| Application requests | `/oauth/authorize`, `/oauth/consent/:id` | Approve what an application may see |
| Other devices | `/oauth/device`, `/oauth/ciba` | Approve a TV, a command line tool or a request started elsewhere |
| Sign out | `/logout`, `/oauth/end-session` | Sign out here and from the application |
| Account home | `/account` | Overview of the account |
| Profile | `/account/profile`, `/account/settings` | Profiles, picture, language, time zone |
| Security | `/account/security`, `/account/phone` | Change password, email, username and phone |
| Second factors | `/account/mfa` | Authenticator app, passkeys, SMS, email codes, backup codes |
| Sessions and devices | `/account/sessions`, `/account/devices` | See and end sessions, forget trusted devices |
| Connected accounts and apps | `/account/identities`, `/oauth/grants` | Link or remove providers, take back an application's access |
| Data and deletion | `/account/data`, `/account/delete` | Consent records, download personal data, delete the account with a grace period |
| When something is wrong | `/account-locked`, `/tenant-unavailable`, `/service-unavailable`, `/too-many-requests`, `/no-access` | A clear page for each case |
