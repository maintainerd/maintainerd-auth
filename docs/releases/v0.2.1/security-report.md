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
| Clear text storage of sensitive information | Sign-in in the console and the login app, 3 places | Only the fact that a sign-in is under way and its public state are stored. The names now say so |
| Incomplete string escaping | A browser test | Rewritten |

### Not a problem, with the reason

| Rule | Place | Why it stays |
|---|---|---|
| Weak password hashing | `hash.go` | SHA-256 shortens a long password before bcrypt, which does the slow hashing. Argon2id is the default |
| Weak password hashing | `pkce.go` | PKCE (RFC 7636) prescribes SHA-256. The other values are random and long, so a slow hash adds nothing |
| Weak password hashing | `migration.go` | A checksum of the database migrations, not a password |
| Weak cryptography | `hibp.go` | The list of leaked passwords (Have I Been Pwned) is asked with SHA-1. Only the first five characters leave the server |
| Request to an address from user input | `service_federation.go` | An administrator tests a sign-in provider. The connection refuses private and local addresses |
| Redirect to an address from user input | `handler_session.go` | The address must be exactly one that the app registered |
| Token read without checking its signature | `request_tenant.go` | It only decides which company's rules apply as well. The token endpoint checks the signature before anything is trusted |
| Log entries created from user input | Two places that log a company's number | A number cannot hold a line break |
| Page text used as HTML | `AvatarField.tsx` | The preview of a picture the person just picked, as an image address of the browser itself |
| Check that a user controls | The callback of the console sign-in | It only chooses which message to show. The server decides who is signed in |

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
