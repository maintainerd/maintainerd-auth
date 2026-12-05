# PLT-007: Outbound SMTP uses opportunistic STARTTLS (unmaintained gomail.v2) and ignores the tenant's `encryption` setting, so TLS can be stripped and reset/magic links read in transit

| Field | Value |
|---|---|
| Status | ✅ Done (test_mode still unused) |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code, including vendored `gopkg.in/gomail.v2`) |
| Mode | Both |
| Component | `internal/platform/email/smtp.go`, `internal/platform/email/factory.go`, `internal/notifier/model_email_config.go`, `validation_email_config.go`, `go.mod` |
| Standard | OWASP ASVS V9.2.1 (TLS for outbound connections), CWE-319, CWE-757 |

## Summary
Email is the transport for password-reset links, magic-link logins, invites and verification codes. The SMTP sender uses `gomail.NewDialer(host, port, user, pass)`. gomail only does implicit TLS on port 465. On any other port it upgrades **only if the server advertises STARTTLS** and otherwise continues in cleartext. An on-path attacker can strip `STARTTLS`, read every message, and, by advertising only `AUTH LOGIN`, receive the SMTP username and password. gomail's `loginAuth` sends credentials over an unencrypted connection when LOGIN is advertised. The admin-configurable `encryption` field (`tls`/`ssl`/`none`), plus `reply_to` and `test_mode`, are stored but never read by the delivery code. gomail.v2 has not been released since 2016.

## Evidence
`internal/platform/email/smtp.go:58-63`:
```go
d := gomail.NewDialer(p.host, p.port, p.user, p.pass)
d.TLSConfig = &tls.Config{
    MinVersion: tls.VersionTLS12,
    ServerName: p.host,
}
if err := d.DialAndSend(m); err != nil {
```
Vendored `gopkg.in/gomail.v2@v2.0.0-20160411212932-81ebce5c23df/smtp.go:81-85` (opportunistic):
```go
if !d.SSL {
    if ok, _ := c.Extension("STARTTLS"); ok {
        if err := c.StartTLS(d.tlsConfig()); err != nil {
```
`.../auth.go:17-29`: `loginAuth.Start` allows a non-TLS connection whenever the server lists `LOGIN`. `smtp.go:94-100` picks `loginAuth` when `LOGIN` is advertised without `PLAIN`.

`internal/platform/email/factory.go:166-170` selects `provider, host, port, username, password_encrypted, from_address, from_name, status`, which omits `encryption`, `reply_to` and `test_mode`. `internal/notifier/model_email_config.go` defines `Encryption *string`, `ReplyTo`, `TestMode`, and `validation_email_config.go:30-32` accepts `tls|ssl|none`. `grep -rn "Encryption\|TestMode\|ReplyTo" internal/platform/email` finds no consumer.

`go.mod:58`: `gopkg.in/gomail.v2 v2.0.0-20160411212932-81ebce5c23df`.

## Impact / failure scenario
An attacker positioned between the auth server and the SMTP relay (shared cloud network, compromised egress proxy, DNS/BGP hijack of the relay hostname) downgrades the session. They obtain live password-reset and magic-link URLs, which give direct account takeover within the 1 h / 15 min TTL, and the tenant's SMTP credentials. A tenant that chose `encryption: tls` believes TLS is mandatory when it is not. A tenant that enabled `test_mode` expecting no real delivery still sends real mail.

## Root cause
Reliance on a library default (opportunistic TLS) plus configuration fields that were modelled in the API and DB but never wired into the sender.

## Recommended fix
- Replace gomail.v2 with a maintained client (for example `github.com/wneessen/go-mail`) or drive `net/smtp` directly, and map `encryption`: `ssl` means implicit TLS, `tls` means **mandatory** STARTTLS (fail if not offered), `none` is allowed only in development.
- Default to mandatory TLS when `encryption` is unset in production.
- Wire `reply_to`. Implement `test_mode` (log metadata only, no delivery) or remove it.
- Verify the server certificate against `host` (already set via `ServerName`) and never fall back to unauthenticated plaintext AUTH.

## Acceptance criteria
- [ ] Against a test SMTP server that does not advertise STARTTLS, a tenant with `encryption=tls` gets a delivery error and no message is sent.
- [ ] No AUTH exchange ever occurs on a non-TLS connection (outside loopback in development).
- [ ] `reply_to` appears in sent headers. `test_mode` behaviour is implemented or removed.

## Tests to add
- Provider tests with a fake SMTP server (with and without STARTTLS, LOGIN-only AUTH) asserting refusal.
- Factory test asserting `encryption` is read and mapped.

## Related
- PLT-024 (plain-text template escaping), 06-idp-users-privacy (email change/verification flows), 03 (reset/magic-link token lifetime).

## Fix 2026-11-28 (second pass)
Commit `277bafa1`.
- `smtpProvider.deliver` sends with `net/smtp`; gomail now only builds the message. It honours `email_config.encryption`:
  - `ssl`: implicit TLS.
  - `tls`: mandatory STARTTLS. If the server does not offer it, the send fails before any credential or message is sent.
  - `none`: allowed only when `APP_ENV=development`.
  - Unset: `ssl` on port 465, mandatory STARTTLS otherwise.
  - TLS 1.2 minimum, certificate verified against `host`.
- Auth uses PLAIN, or LOGIN when that is the only mechanism offered. Both refuse a non-TLS connection except to loopback, so gomail's cleartext `AUTH LOGIN` path is gone.
- `reply_to` is read by the factory (`COALESCE(...)`) and set as `Reply-To`. `encryption` is read too.
- Tests: `TestSMTPProvider_RefusesCleartext` (a STARTTLS-stripped, LOGIN-only server gets neither AUTH nor MAIL with encryption unset or `tls`, and `none` is refused in production). It failed on the old provider. The three existing mock-server tests now opt into `none` in development. The email, notifier, invite and branding packages pass.
Not done:
- `test_mode` is still stored but unused.
- Replacing gomail.v2 for message building (it no longer touches the transport).
Dev note: a local mail catcher without STARTTLS (mailpit/mailhog) needs `encryption = none` on its email config, which is allowed only with `APP_ENV=development`.
