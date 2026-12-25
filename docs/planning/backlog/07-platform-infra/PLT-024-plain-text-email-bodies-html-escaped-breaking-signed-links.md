# PLT-024: Plain-text email parts are rendered with `html/template`, so `&` in password-reset and magic links becomes `&amp;` and the signed link breaks

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code + reproduced with stdlib `html/template` in /tmp) |
| Mode | Both |
| Component | `internal/platform/email/template.go`, `internal/platform/templates/emailtemplate/*.go` |
| Standard | — |

## Summary
`RenderTemplate` uses `html/template` for the HTML part, which is correct, and also for `BodyPlain`. In a text context `html/template` HTML-escapes interpolated values, so a URL like `…?client_id=a&expires=…&sig=…&token=…` is emitted as `…?client_id=a&amp;expires=…&amp;sig=…`. Text-only mail clients and many "copy link" flows then send parameters named `amp;expires` and `amp;sig`, and `signedurl.ValidateSignedURL` rejects them as "missing required parameters". Users on plain-text clients cannot complete password reset or magic-link login.

## Evidence
`internal/platform/email/template.go:8` imports `html/template`. `:61-70`:
```go
if row.BodyPlain != nil && *row.BodyPlain != "" {
    plainTmpl, err := template.New("plain").Parse(*row.BodyPlain)
    ...
    if err := plainTmpl.Execute(&plainBuf, data); err != nil {
```
`internal/platform/templates/emailtemplate/magic_link.go:24-28` (`MagicLinkEmailPlain`) interpolates `{{.MagicLinkURL}}` in plain text, and `forgot_password.go:27-32` (`ForgotPasswordEmailPlain`) does the same with `{{.ResetURL}}`. Email verification uses a code, and invite has no plain part. Other plain templates (`ciba_notification.go:14` with `ClientName`/`BindingMessage`) are also HTML-escaped, which is cosmetic but wrong.
Reproduction (stdlib only, in `/tmp`): executing `{{.MagicLinkURL}}` with `https://acme.identity.example.com/magic-link?client_id=abc&expires=1760000000&sig=AbC-_%3D&token=xyz` printed `...client_id=abc&amp;expires=1760000000&amp;sig=AbC-_%3D&amp;token=xyz`.

## Impact / failure scenario
Account recovery and passwordless login fail for users of text-only clients or clients that prefer the `text/plain` alternative (some corporate gateways strip HTML). The result is support load and lockouts.

## Root cause
Using the HTML engine for a non-HTML MIME part.

## Recommended fix
Render `BodyPlain` with `text/template`. The plain part is not HTML, so contextual escaping is unnecessary. Keep `html/template` for `BodyHTML`. Optionally validate tenant templates at save time by parsing both.

## Acceptance criteria
- [x] The rendered plain-text part contains the exact signed URL, byte-for-byte equal to the generated link.
- [x] The HTML part remains contextually escaped.

## Tests to add
- `template_test.go`: render a plain template containing a URL with `&`, and assert no `&amp;`. Render the HTML template and assert the `href` is properly escaped.

## Related
- PLT-007 (email transport), PLT-008 (html/template CVEs, which apply to the HTML part).

## Fix 2026-11-28 (second pass)
Commit `5ee2830f`. `RenderTemplate` (`internal/platform/email/template.go`) parses `BodyPlain` with `text/template`; `BodyHTML` still uses `html/template`. Test `TestRenderTemplate_PlainPartIsNotHTMLEscaped`: the plain part equals the signed link byte for byte, and the HTML `href` is still escaped (`&amp;`). It failed on the old code.
Not done: parsing both parts at template save time (optional in the ticket).

## Fix 2026-12-26 (the emails this ticket is about)
The November fix changed `email.RenderTemplate`, but password reset, magic link and invite rendered their own bodies and still wrote `&amp;` into the plain-text link. They now share that renderer (ARC-005).
