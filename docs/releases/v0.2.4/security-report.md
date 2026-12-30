# Security report of v0.2.4

What the audit and the scanners reported while this release was made, and what happened with each finding. How to report a problem yourself is in the [security policy](../../../SECURITY.md). The full audit, with a report for every feature and the standards it maps to, is in [`docs/security/`](../../security/README.md).

**Known open security problems in this release: none.** The six findings below were all fixed. Each has a test that runs the attack and checks it fails.

Every attack ran against a test copy, from an empty database. The public demo was never attacked. Where an attack worked, it was fixed before the way it worked was written down.

## Summary

| Source | Reported | What happened |
|---|---|---|
| Self-audit: reading the code and attacking a test copy | 6 | All fixed, see below |
| GitHub code scanning (CodeQL: Go, TypeScript, Python) | 0 in new code | |
| Semgrep | 0 new | |
| Go packages with a known vulnerability (`govulncheck`) | 0 that this product reaches | A watch now warns when a new one appears |
| Web packages (`npm audit`), both those that ship and those that only build and test | 0 | |
| Container image (Trivy, High and Critical) | 0 | The release job stops when there is one |
| Secrets in the source code and its history (Gitleaks) | 0 | |
| Attacks against the running product (ZAP) | 0 new | |
| Licenses of all packages | Allowed ones only | |

## The six findings

Each finding has a ticket, a fix in the server, and a regression test that attacks the server and checks the hole is shut.

### 1. A burst of guesses outran the limit ([AUN-041](../../planning/backlog/03-authn-mfa-sessions/AUN-041-online-guessing-metered-read-then-write.md))

| | |
|---|---|
| Before | Each wrong password or code was counted **after** it was checked. Guesses sent at the same moment all read the same old count and were all checked before the lockout caught up, so about twenty of forty got through before the fifth should have locked the account |
| Now | A guess takes one of the remaining places **before** it is checked. However many arrive together, only as many as the limit allows are ever compared |
| Test | `TestAttack_PWD_A01`, `TestAttack_MFA_A01` send a burst and assert no more than the limit is checked |

### 2. Single-use tokens could be used more than once ([OAU-053](../../planning/backlog/02-oauth-oidc-flows/OAU-053-single-use-markers-check-then-set.md))

| | |
|---|---|
| Before | A DPoP proof, a client assertion and a back-channel logout token were marked used in two steps: check, then set. The same token sent many times at once passed the check before any copy set the mark, so it was accepted more than once (a DPoP proof up to three times) |
| Now | The mark is taken in one step (`ClaimJTI`, a single Redis set-if-absent). The first copy wins; every other is refused |
| Test | `TestAttack_OAU_A11` and the race tests replay one proof in parallel and assert exactly one success |

### 3. CIBA accepted a client that cannot authenticate ([OAU-054](../../planning/backlog/02-oauth-oidc-flows/OAU-054-ciba-accepts-public-client.md))

| | |
|---|---|
| Before | Back-channel sign-in accepted a public client with no secret, and did not cap how many unanswered approval prompts one person was sent. The public client id alone could be used to send prompts to your users and to learn which addresses exist |
| Now | CIBA needs a client that can authenticate (a secret or a signing key), and sends at most three unanswered prompts to one person. An inactive account is not mailed |
| Test | The CIBA tests assert a public client is refused and the cap holds |

### 4. A re-encoded upstream token replayed ([IDP-113](../../planning/backlog/06-idp-users-privacy/IDP-113-upstream-token-single-use-keyed-on-text.md))

| | |
|---|---|
| Before | A sign-in token from an upstream provider (Google, GitHub and the others) was kept single-use by its exact text. The same token encoded again — a spare byte, different base64 padding — read as a new token and was exchanged again |
| Now | It is kept single-use by what it says: the verified claims in a fixed form. A re-encoding of the same token is refused |
| Test | The federation exchange test sends a re-encoded copy and asserts it is refused |

### 5. A JOSE `crit` header was ignored ([OAU-055](../../planning/backlog/02-oauth-oidc-flows/OAU-055-jose-crit-header-ignored.md))

| | |
|---|---|
| Before | The `crit` header lists extensions the reader must understand or reject the token. Our token, client-assertion and DPoP checks ignored it, so a token could carry a protection we did not apply |
| Now | A token that carries a `crit` extension we do not implement is refused |
| Test | `critical_test.go` asserts a token with an unknown `crit` entry is refused; the assertion and DPoP parsers call the same check |

### 6. Emailed links outlived a credential change ([AUN-042](../../planning/backlog/03-authn-mfa-sessions/AUN-042-emailed-links-survive-credential-change.md))

| | |
|---|---|
| Before | A password-reset or sign-in link left in an old mailbox still worked after the email address or the password changed. Someone who reached an old mailbox could still use it |
| Now | Emailed links for an account are revoked when its email address or password changes |
| Test | The reset and sign-in tests change a credential and assert the earlier link no longer works |

## New in this release, and how it is protected

| New | Protection |
|---|---|
| The attempt gate (`internal/platform/security/attempt_gate.go`) | A small Redis script takes a place before each guess or send. It is nil-safe: with no limiter it does nothing, so a misconfiguration cannot lock everyone out |
| `ClaimJTI` single-use (`internal/platform/cache`) | One set-if-absent with a time to live. It is the only way single-use is decided now, so the two-step race cannot return |
| CVE watch (`.github/workflows/cve-watch.yml`) | A daily job matches new CVEs against the packages we use and opens an issue, so a new one does not wait for the next audit |

## Known limits

- No independent company has tested this release. The audit and the [tests](test-report.md) were made by the maintainer with an AI assistant.
- The attacks ran on a test copy, never on the public demo.
- An API that only checks the signature of a token cannot see that an account is closed. It accepts the token until it expires. [Introspection](../../integration.md#6-introspection-and-revocation) sees it at once.
- [OpenSSF Scorecard](https://scorecard.dev/viewer/?uri=github.com/maintainerd/maintainerd-auth) lowers the score because changes are merged by one maintainer without a second reviewer.
- FAPI 2.0 and other parts that are not implemented are in [Conformance](../../operations/conformance.md).
