# PLT-069: An email or SMS template without its link or code could be saved, and so could a mail server that can never be reached

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | internal/branding, internal/notifier, web/console |

## What happened
- An invitation, password reset, sign-in link or code template could be saved **without its link or code**, or with a variable that does not exist. The first sends a message nobody can act on; the second fails when it is sent, while a person waits. The console said "updated successfully".
- A variable in the subject was accepted and reached people as `{{.InviteURL}}`.
- The mail host accepted `http://smtp.x.com` and `smtp x com`, which stops every email.
- The email settings said a password is stored ("unchanged") when there is none.
- Switching a template off did not say that people then may get no email at all.

## Fix
The server fills a template with sample values before it saves it: unknown variables are refused, and the link or code must appear in every part (Amazon Cognito asks for its code placeholder in the same way). The subject must be plain text on one line. The host must be a host name or IP address. The API says whether a password is stored (`password_set`), never the password. The switch-off window says what follows. Template errors name the line.

## Proof
`TestCheckTemplateParameters`, `TestEmailTemplateSubjectIsPlain`, `TestEmailConfigHostShape`; by hand.
