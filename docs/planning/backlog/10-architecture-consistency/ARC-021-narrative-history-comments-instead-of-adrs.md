# ARC-021: Decisions and incident history are written as long narrative comments in code, with no ADRs — some have already gone stale

| Field | Value |
|---|---|
| Status | 🟨 Partial (rows 5 permission_tier, 6, 7, 8 oauth/routes, 9 provider_profiles/handler_client_grpc, 11 and 48 more files with long blocks still open) |
| Type | Maintainability |
| Severity | Low |
| Confidence | Confirmed |
| Component | repo-wide; heaviest in `internal/{user,oauth,authn,client,mfa,tenant,branding,iam}` |

## Summary
To be fair first: the comments in this repo are mostly *good*. They explain security reasoning, cite RFCs, and say why a choice fails closed. That is the opposite of careless code. The problem is where that knowledge lives:
- 194 comment lines narrate history ("used to", "was missed", "previously", "the old …", "no longer");
- about 70 comment blocks are 15 lines or longer (up to 38 lines outside `doc.go`);
- decisions such as "first-party is decided by domain, not by a flag" exist only as a 37-line comment above one function;
- there is no `docs/adr/`.

History comments rot when the code moves. One already contradicts the line below it. They also make the diff of every refactor noisy, and they hide the actual rule from someone reading the docs.

## Evidence
Stale comment contradicted by the next line (`internal/mfa/service_mfa.go:81-85`):
```go
	if err := checkMFARateLimit(key); err != nil {
		// Forbidden, not Unauthorized: apperror has no 429 type, and a 401 here
		// would make the SPA tear down a session that is perfectly valid.
		return apperror.NewTooManyRequests("too many verification codes requested; try again later")
```
A decision record embedded in code (`internal/client/service_client.go:301-338`, 37 lines). Excerpt:
```go
// First-party is decided by DOMAIN, not by a flag on the row: a client is
// first-party when its registered domain shares a registrable domain (eTLD+1)
// with this deployment's own public hostname.
…
// It deliberately does NOT read c.IsSystem. A boolean on the row is a second,
// hand-maintained answer to a question the domain already answers, and the two
// drift: …
```
Incident narrative in routing code (`internal/server/router.go:106-110`): "The full variant, not OAuthInternalRoute: that one passes nil… left RFC 7591/7592 and the whole key lifecycle reachable on no port at all."

## Target pattern
TARGET-ARCHITECTURE R26.
- Code comments state the current rule and *why* in at most ~8 lines.
- Decisions go in `docs/adr/NNNN-<title>.md` (context, decision, consequences), referenced from code as `// See ADR-0007.`
- Incident history goes in the commit message or the ticket, not the source.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/mfa/service_mfa.go:81-82` | stale comment ("apperror has no 429 type") | ⬜ Todo |
| 2 | `internal/client/service_client.go:301-338` | 37-line decision record → ADR "first-party by eTLD+1" (see TOK-009) | ⬜ Todo |
| 3 | `internal/client/cors_origins.go:31-68` | 38-line CORS design narrative → ADR | ⬜ Todo |
| 4 | `internal/platform/security/strength.go:9-44` | 36-line block | ⬜ Todo |
| 5 | `internal/shared/domain.go:11-39`, `permission_tier.go:54-76` | 29- and 23-line blocks | ⬜ Todo |
| 6 | `internal/secpolicy/validation_setting.go:540-566`, `password_policy.go:120-126` ("aliases exist in FOUR places") | design + admitted duplication → fix the duplication instead (ARC-005) | ⬜ Todo |
| 7 | `internal/iam/types.go:107-131`, `grpc_helpers.go:183-206` | 25/24-line blocks | ⬜ Todo |
| 8 | `internal/oauth/routes.go:190-213`, `internal/server/router.go:65-72,106-110,126-139` | routing decisions + incident history | ⬜ Todo |
| 9 | `internal/mfa/handler_mfa.go:65-88`, `internal/idp/provider_profiles.go:13-36`, `internal/client/handler_client_grpc.go:660-682` | 23–24-line blocks | ⬜ Todo |
| 10 | `internal/server/handlers.go:190-191`, `internal/user/handler_user_grpc.go:452-460`, `internal/iam/handler_service_grpc.go:254-256` | "this lane was missed" history (fix the pattern, ARC-001) | ⬜ Todo |
| 11 | History-narrative comment lines per package (non-test): user 38, oauth 33, authn 20, platform 18, client 16, mfa 11, idp 9, iam 8, server 7, setup 7, tenant 6, federation 6 | narrative comments | ⬜ Todo |
| 12 | `internal/event/doc.go` (61 lines), `internal/platform/apperror/apperror.go:1-26` | package docs (appropriate place) | ✅ Done |
| 13 | `cmd/server/*` purpose comments | short, as `code-structure.md` asks | ✅ Done |

## How to enforce going forward
A small CI script fails on comment blocks longer than 15 lines outside `doc.go` and package headers, and warns on the phrases `used to|was missed|previously|no longer` in non-test Go. Add `docs/adr/0000-template.md` and an "ADR needed?" checkbox to the PR template.

## Related
TOK-009 (the eTLD+1 decision itself), ARC-001, ARC-005, ARC-015

## Fix 2026-12-04
- New `docs/adr/`: `0000-template.md`, `0001-first-party-clients-by-registrable-domain.md`, `0002-cors-origins-from-client-registrations-bearer-only.md`, `0003-password-strength-scores-guessability.md`.
- Row 1 done: the stale "apperror has no 429 type" comment now matches the code (429).
- Row 2 done: `IsFirstPartyClient` comment (now in `client/service_client_public.go`) is the rule + security why + ADR-0001 link.
- Row 3 done: `CORSOriginResolver` comment -> rule + why + ADR-0002.
- Row 4 done: `platform/security/strength.go` header -> 5 lines + ADR-0003.
- Row 5 part: `shared/domain.go` `SameRegistrableDomain` -> 7 lines + ADR-0001.
- Row 8 part / row 10 part: router.go incident comments (console sign-in, DCR mount) and handlers.go ("was the only handler missing", DPoP "nothing verified it") rewritten as the current rule.
- Row 11 part: history narratives in the OTP send throttle, client_id generation and the two MFA step-up guards (`mfa/handler_mfa.go`) rewritten as rules. Security reasons kept everywhere.
- `code-structure.md` states the comment/ADR rule.
- Open: the remaining long blocks (50 files, listed in `longCommentAllowList`), row 6 (secpolicy alias duplication is an ARC-005 code fix), row 7, oauth/routes.go, provider_profiles.go, handler_client_grpc.go and the per-package history lines.

**Tests:** new `tests/arch/comments_test.go`: `TestCommentBlocksStayShort` (comment block over 15 lines outside doc.go and package headers; 50 files allow-listed, may only shrink). Ran `./internal/{mfa,client,shared,platform/security,server}`, `./tests/arch`.

**DB:** none
