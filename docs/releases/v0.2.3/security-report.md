# Security report of v0.2.3

What the scanners and the tests reported while this release was made, and what happened with each finding. How to
report a problem yourself is in the [security policy](../../../SECURITY.md).

**Known open security problems in this release: none.** The findings below that stay are listed with the reason.

## Summary

| Source | Reported | What happened |
|---|---|---|
| Testing by hand and reading the code | 2 protections that were not complete | Completed, see below |
| GitHub code scanning (CodeQL: Go, TypeScript, Python) | 0 in new code | |
| Semgrep | 0 new | |
| Go packages with a known vulnerability (`govulncheck`) | 0 that this product reaches | |
| Web packages (`npm audit`), both those that ship and those that only build and test | 0 | |
| Container image (Trivy, High and Critical) | 0 | The release job stops when there is one |
| Secrets in the source code and its history (Gitleaks) | 0 | |
| Attacks against the running product (ZAP) | 0 new | |
| Licenses of all packages | Allowed ones only | |

## Two protections that are complete now

Nobody could get in because of these. They are here because a protection that says more than it does is a security matter.

**The account holder is told about a new device** ([AUN-040](../../planning/backlog/03-authn-mfa-sessions/AUN-040-nobody-is-told-about-a-new-device.md)).

| | |
|---|---|
| Before | The switch "New Device Notification" said that users are alerted. The sign-in log got an entry, and nobody an email. A sign-in with a second factor was not looked at |
| Now | The account holder gets an email with the browser, the system and the address, after every way to sign in here |
| Limits | A device is a browser on a system. Somebody with the same browser on the same system as the account holder is not a new device; two addresses within 15 minutes are still reported in the log |

**The encryption key can be replaced completely** ([PLT-074](../../planning/backlog/07-platform-infra/PLT-074-the-encryption-key-cannot-be-replaced-completely.md)).

| | |
|---|---|
| Before | After a change of `APP_ENCRYPTION_KEY`, a stored secret moved to the new key only when somebody saved it again. Secrets of authenticator apps never did, so the old key had to stay |
| Now | `auth reencrypt` moves all of them. It fails when a value cannot be read, so nobody removes a key that is still needed |
| If your key leaked | Replace it as the [runbook](../../operations/operator-runbook.md#replacing-the-encryption-key) says, and also renew the secrets themselves: who had the key and a copy of the database could read them |

## GitHub code scanning (CodeQL)

No new alert on the code of this release. The places that the scan of v0.2.1 named are unchanged, and so are the
[reasons why they stay](../v0.2.1/security-report.md#not-a-problem-with-the-reason).

## New in this release, and how it is protected

| New | Protection |
|---|---|
| Email about a new device | Goes to a verified address only. The browser is named from a fixed list, never copied from the request, so a sign-in cannot put a text or a link into the email. It is sent beside the answer, so a sign-in does not get slower |
| `auth reencrypt` | A command inside the server's container, with no address on the network. It writes no secret to the log, only the table and the number of the row |

## Known limits

- No independent company has tested this release. The [tests](test-report.md) were made by the maintainer with an AI assistant.
- An API that only checks the signature of a token cannot see that an account is closed. It accepts the token until it
  expires. [Introspection](../../integration.md#6-introspection-and-revocation) sees it at once.
- [OpenSSF Scorecard](https://scorecard.dev/viewer/?uri=github.com/maintainerd/maintainerd-auth) lowers the score because
  changes are merged by one maintainer without a second reviewer.
- FAPI 2.0 and other parts that are not implemented are in [Conformance](../../operations/conformance.md).
