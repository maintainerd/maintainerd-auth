# Security report of v0.2.1

What the scanners reported while this release was made, and what happened with each finding. How to report a problem
yourself is in the [security policy](../../../SECURITY.md).

**Known open security problems in this release: none.** The findings below that stay are listed with the reason.

## Summary

| Source | Reported | What happened |
|---|---|---|
| GitHub code scanning | 549 alerts | 544 were in test reports kept in the repository, not in the product: removed. The rest is listed below |
| Go packages with a known vulnerability (`govulncheck`) | 0 that this product reaches | All packages updated anyway |
| Web packages that ship (`npm audit`) | 0 | |
| Web packages used only to build and test (`npm audit`) | 9, one of them critical | All updated, 0 left |
| Container image (Trivy, High and Critical) | The release job stops when there is one | |
| Secrets in the source code and its history (Gitleaks) | 0 | |
| Testing by hand | 8 problems with an effect on security | All fixed, listed below |

## GitHub code scanning (CodeQL)

### In generated files

544 alerts pointed at the HTML reports that the browser tests write (`docs/qa/reports/*/html`). They hold the program
code of the report viewer and were never part of the product. They are deleted, git ignores new ones, and the scan
leaves out `docs/`.

### Fixed in the product

| Rule | Place | Change |
|---|---|---|
| Incorrect conversion between integer types | Token and session lifetimes of a client | The limits are compared in one type, so no value can wrap around |
| Log entries created from user input | Workload identity and consent, 4 places | Line breaks are removed before a value is logged |
| Clear text storage of sensitive information | Sign-in in the console and the login app, 3 places | No password or token was stored, only the fact that a sign-in is under way and its public state. The misleading names are changed |
| Check that a user controls | The callback of the console sign-in | It only chose which message to show; gone with the new names |
| Incomplete string escaping | A browser test | Rewritten |

### Not a problem, with the reason

The scan of the final code, with the same rules as on GitHub, names these 11 places. The first two were still open on
GitHub when this was written; we tried to misuse both on a running copy.

| Rule | Place | Why it stays |
|---|---|---|
| Redirect to an address from user input | `internal/oauth/handler_session.go` | After signing out, the address must be exactly one that the app registered. 18 attempts (another site, look-alike hosts, extra parts, line breaks, `javascript:`) all ended on our own sign-out page |
| Log entries created from user input | `internal/iam/service_policy_bundle.go` | The text values are cleaned first, and the company's number cannot hold text. A forged log line with line breaks came out as one harmless line |
| Log entries created from user input | `internal/iam/handler_authorization.go` | The same: cleaned text, and a number |
| Weak password hashing | `internal/platform/security/hash.go` | SHA-256 shortens a long password before bcrypt, which does the slow hashing. Argon2id is the default |
| Weak password hashing | `internal/platform/crypto/pkce.go` | Codes and tokens are random and long, so a slow hash adds nothing |
| Weak password hashing | `internal/authn/handler_reset_password.go` | The same for the token of a password reset |
| Weak password hashing | `internal/platform/database/migration/migration.go` | A checksum of the database migrations, not a password |
| Weak password hashing | `internal/platform/security/hibp.go` | The list of leaked passwords (Have I Been Pwned) is asked with SHA-1. Only the first five characters of the hash leave the server |
| Request to an address from user input | `internal/idp/service_federation.go` | An administrator tests a sign-in provider. The connection refuses private and local addresses |
| Token read without checking its signature | `internal/platform/middleware/request_tenant.go` | It only decides which company's rules apply as well. The token endpoint checks the signature before anything is trusted |
| Page text used as HTML | `web/identity/src/pages/account/profiles/AvatarField.tsx` | The address of the preview picture. A picture address cannot run a script |

## Found by testing by hand

These were in v0.2.0 and are fixed in this release.

| Problem | Ticket |
|---|---|
| An administrator could remove the second factor of the company's owner | AUN-035 |
| The owner could delete the own account and leave the company without an owner | IDP-054 |
| A formula sent as the browser's name ran when the exported event list was opened in a spreadsheet | DAT-031 |
| People behind one internet address could lock each other out of signing in | PLT-064 |
| Saving a client could erase its certificate thumbprint and session limits without a word | UIX-372 |
| A company could lock itself out with an IP rule, maintenance mode or a very low request limit | IDP-052, TEN-033 |
| No email arrived about a locked account, although it was switched on | AUN-036 |
| Signed out in one tab, the other tab still showed the name and email | UIX-356 |

No case is known in which somebody used one of them.

## Known limits

- No independent company has tested this release. The [tests](test-report.md) were made by the maintainer with an AI assistant.
- [OpenSSF Scorecard](https://scorecard.dev/viewer/?uri=github.com/maintainerd/maintainerd-auth) lowers the score because
  changes are merged by one maintainer without a second reviewer.
- FAPI 2.0 and other parts that are not implemented are in [Conformance](../../operations/conformance.md).
