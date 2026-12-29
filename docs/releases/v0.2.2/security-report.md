# Security report of v0.2.2

What the scanners and the tests reported while this release was made, and what happened with each finding. How to
report a problem yourself is in the [security policy](../../../SECURITY.md).

**Known open security problems in this release: none.** The findings below that stay are listed with the reason.

## Summary

| Source | Reported | What happened |
|---|---|---|
| Testing by hand and reading the code | 1 problem (medium) | Fixed, see below |
| GitHub code scanning (CodeQL: Go, TypeScript, Python) | 3 in new code | Fixed before they reached `main`. No new alert on the code of this release |
| Semgrep | 0 new | |
| Go packages with a known vulnerability (`govulncheck`) | 0 that this product reaches | |
| Web packages (`npm audit`), both those that ship and those that only build and test | 0 | |
| Container image (Trivy, High and Critical) | 0 | The release job stops when there is one |
| Secrets in the source code and its history (Gitleaks) | 0 | |
| Attacks against the running product (ZAP) | 0 new | |
| Licenses of all packages | Allowed ones only | The font Inter is new: [notices](../../../THIRD_PARTY_NOTICES.md) |

## The problem that was fixed

**A closed account's access tokens stayed useful for a short time** ([OAU-052](../../planning/backlog/02-oauth-oidc-flows/OAU-052-tokens-of-a-closed-account-are-still-vouched-for.md), medium).
It is in v0.2.1 and every version before it.

| | |
|---|---|
| Who is affected | Installations whose apps use sign-in on a device or by email approval, or token exchange |
| What was wrong | After an administrator suspended, deactivated or deleted an account: introspection still called the access tokens of those two ways of signing in active, and any access token of the account could be exchanged for a new one |
| How long | Until the access token expired, 15 minutes by default. An exchanged token starts its own time, so it could be stretched |
| What was not affected | New sign-ins, sessions and refresh tokens: they ended at once. Our own pages and `userinfo` refused the token at once |
| What happens now | Introspection and token exchange ask whether the person behind a token still has an open account and a live session. If not, the answer is "not active" and `invalid_grant` |
| Fixed with it | Apps are told by back-channel logout when an account is deleted, not only when it is suspended; a sign-in code of a deleted account answers `invalid_grant` instead of a server error |
| How it was tested | [15 scenarios by hand](../../qa/reports/2026-12-29-offboarding/log.md), of which 8 fail on the version before and all pass now, and automatic tests of the server and in the browser |

It was found by the maintainer while answering a question of a reader. No case is known in which somebody used it.

## GitHub code scanning (CodeQL)

### Fixed in new code

| Rule | Place | Change |
|---|---|---|
| Regular expression without an anchor | A browser test | It names the whole address |
| Incomplete string escaping | A browser test | Rewritten |
| A stand-in that does nothing | A unit test | Rewritten |

### Not a problem, with the reason

The places that the scan of v0.2.1 named are unchanged, and so are the [reasons why they stay](../v0.2.1/security-report.md#not-a-problem-with-the-reason).

## New in this release, and how it is protected

| New | Protection |
|---|---|
| Uploading pictures (logo, tab icon, pictures of the sign-in page) | Only for administrators who may change the branding. The server reads the content, not the name: PNG, JPEG, WebP or GIF up to 2 MB. SVG is refused, because it can hold a script |
| Pictures that everyone can load, without signing in | Served with their exact type and `nosniff`, under an address with a random id |
| Pictures by link | Web addresses only; `javascript:`, `data:` and `ftp:` are refused by the page and by the server |
| Colors and names of a theme in emails | Escaped and checked as a color, so they cannot add code to an email |

## Known limits

- No independent company has tested this release. The [tests](test-report.md) were made by the maintainer with an AI assistant.
- An API that only checks the signature of a token cannot see that an account is closed. It accepts the token until it
  expires. [Introspection](../../integration.md#6-introspection-and-revocation) sees it at once.
- [OpenSSF Scorecard](https://scorecard.dev/viewer/?uri=github.com/maintainerd/maintainerd-auth) lowers the score because
  changes are merged by one maintainer without a second reviewer.
- FAPI 2.0 and other parts that are not implemented are in [Conformance](../../operations/conformance.md).
