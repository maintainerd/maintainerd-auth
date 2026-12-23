# PLT-046: Template bodies, SMS messages and IP rule descriptions are stored without a content check (blank, unparsable, unbounded)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-TPL-22, C-TPL-23, C-TPL-51, C-TPL-53 and C-SEC-205) |
| Mode | Both |
| Component | `internal/branding/validation_email_template.go`, `validation_sms_template.go`, `internal/secpolicy/validation_ip_restriction_rule.go` |
| Standard | Server rules are at least as strict as the form's, and a stored template renders |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The update DTOs only check that the HTML body / SMS message is non-empty. The server stores a subject of spaces, an HTML or SMS body that is not a valid Go template (`<p>{{.Unclosed</p>`), an SMS message of 5000 characters (no limit; carriers segment at 70/160) and an IP rule description of spaces or any length.

## Evidence
- Direct requests (cases C-TPL-22/23/51/53, C-SEC-205): `PUT /email_templates/{id}` with `body_html: "<p>{{.Unclosed</p>"` → 200; `subject: "   "` → 200; `PUT /sms_templates/{id}` with `message: "{{.OTP"` → 200, with 5000 characters → 200; `POST /ip-restriction-rules` with `description: "   "` → 201.
- Rendering a stored template that does not parse fails at send time (`RenderTemplate`), i.e. when a user waits for a code.

## Impact / failure scenario
One typo in a template breaks every email or SMS the template is used for (login codes, password resets) until someone finds it; it fails for the end users, not at save time.

## Recommended fix
On save, parse every HTML/plain/SMS body with the same `html/template` / `text/template` set the sender uses and answer 400 with the parse error on the body field; trim and require subject, message and descriptions; bound the SMS message (e.g. 1600) and the IP description (255). Use `RuneLength` (see IAM-040).

## Acceptance criteria
- [x] A body that does not parse is refused with 400 and the parse error.
- [x] A whitespace-only subject, message or description is refused.
- [x] An SMS message over the limit is refused.
- [x] The listed cases pass without `knownBug`.

## Tests to add
- Go: validation tests per DTO; a template that parses and renders with its documented parameters.
- Remove the `knownBug('PLT-046', …)` lines from `web/e2e/tests/console/templates/form.spec.ts` and `…/security/ip-rules.spec.ts`.
