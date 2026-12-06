# 10 — Architecture, file/folder structure and pattern consistency

**Verdict.** This is not vibe-coded in the careless sense. The code builds and vets clean, receivers and file roles are uniform, every service returns typed `apperror`s, one envelope and one validation library are used everywhere, gRPC reuses the REST services, migrations are 77/77 on-pattern, and the comments show real security reasoning. Where it *is* inconsistent, the cause is structural. The documented pattern (`deps.go` + `internal/app` adapters, "no globals", platform never imports domains) was never enforced, because `.golangci.yml` runs only `govet` + `staticcheck`. So every feature solved the hard parts its own way: cross-domain data, guards, audit, wiring and validation across transports. The result:
- 133 sibling-domain imports and 52 shadow GORM mappings of other domains' tables;
- 23 process-wide globals with mixed fail-open/fail-closed semantics;
- step-up, tenant-boundary and audit guards applied per route by hand;
- five drifted copies of the tenant-isolation check.

The code's own comments record the consequences: "this lane was missed", "the only write-path handler missing from this block", "two of them used to disagree". The fix is not a rewrite. Freeze drift with ratcheted linters and arch tests (ARC-016), then converge on the pattern that `internal/tenant`, `internal/iam`'s gRPC handlers and `internal/federation`'s validation already demonstrate (see TARGET-ARCHITECTURE.md).

Deliverables: [ARCHITECTURE-CONFORMANCE.md](ARCHITECTURE-CONFORMANCE.md) (conventions + package/web matrices + what to keep) · [TARGET-ARCHITECTURE.md](TARGET-ARCHITECTURE.md) (rules + migration plan).

**Re-audit 2026-11-28.** A blind re-audit found the same drift; the code is unchanged and ARC-001…ARC-021 still hold. New: ARC-022 (access tokens are minted at ten sites, each with its own issuer/audience/realm rule — the architectural side of the external-host "token rejected" problem). Re-audit sections were appended to ARC-005 (six copies of effective-permission resolution with different filters), ARC-006 (`SetUserStatus` check resolved: confirmed; phone validated three ways) and ARC-012 (`SetStatusByUUID` argument-order drift).

<!-- index:start -->
| Status | ID | Severity | Type | Title | Confidence |
|---|---|---|---|---|---|
| ✅ Done | [ARC-001](ARC-001-security-guards-composed-per-route-and-diverge-between-siblings.md) | 🟠 High | Security-relevant design | Security guards (step-up, tenant boundary, rate limiting) are composed by hand per route/handler, so sibling paths diverge | Confirmed |
| 🟨 Partial | [ARC-002](ARC-002-audit-recorded-four-ways-from-handlers-with-silent-gaps.md) | 🟠 High | Security-relevant design | Audit and security events are recorded four different ways, from handlers, through optional setters that silently no-op | Confirmed |
| 🟨 Partial | [ARC-003](ARC-003-process-wide-mutable-globals-wire-security-collaborators.md) | 🟠 High | Architecture | Process-wide mutable globals and function-variable seams wire security collaborators, set from five places, with different nil semantics | Confirmed |
| 🟨 Partial | [ARC-004](ARC-004-domain-boundaries-bypassed-through-shadow-tables-and-foreign-sql.md) | 🟠 High | Architecture | Domain boundaries are bypassed at the persistence layer — 52 shadow GORM mappings, 29 shadow repositories in `internal/app`, raw SQL on other domains' tables | Confirmed |
| 🟨 Partial | [ARC-005](ARC-005-same-rule-implemented-several-times-and-already-drifted.md) | 🟠 High | Consistency | The same rule or helper is implemented in several packages, and the copies have already drifted | Confirmed |
| ✅ Done | [ARC-006](ARC-006-rest-and-grpc-paths-diverge-on-validation-and-tenant-resolution.md) | 🟠 High | Consistency | REST and gRPC paths to the same service diverge on validation, tenant resolution, helpers and error mapping | Confirmed |
| ✅ Done | [ARC-022](ARC-022-access-jwts-minted-at-ten-sites-with-their-own-issuer-audience-rules.md) | 🟠 High | Consistency | Access tokens are minted at ten call sites in six packages, and each site picks its own issuer, audience and realm | Confirmed |
| 🟨 Partial | [ARC-007](ARC-007-error-contract-differs-per-transport-and-leaks-internals.md) | 🟡 Medium | Consistency | The error contract is applied unevenly — raw errors from services, handlers deciding HTTP status from `err.Error()`, internals echoed to clients | Confirmed |
| 🟨 Partial | [ARC-008](ARC-008-context-tracing-logging-and-transactions-drop-the-request-context.md) | 🟡 Medium | Architecture | Context, tracing, logging and transactions drop the request context by convention | Confirmed |
| 🟨 Partial | [ARC-009](ARC-009-layer-responsibilities-leak-across-handler-service-repository.md) | 🟡 Medium | Architecture | Layer responsibilities leak — handlers call repositories and enforce isolation, services hold HTTP handlers, transport builds services | Confirmed |
| 🟨 Partial | [ARC-010](ARC-010-undeclared-shared-kernel-and-direct-cross-domain-imports.md) | 🟡 Medium | Architecture | 133 direct cross-domain imports and a platform→domain import contradict the documented dependency rule; the de-facto "shared kernel" is undeclared | Confirmed |
| 🟨 Partial | [ARC-011](ARC-011-composition-root-platform-and-shared-hold-domain-logic.md) | 🟡 Medium | Architecture | `internal/app`, `internal/server`, `internal/platform` and `internal/shared` hold domain logic, much of it in coverage-ignored packages | Confirmed |
| 🟨 Partial | [ARC-012](ARC-012-constructor-and-injection-styles-differ-per-package.md) | 🟡 Medium | Consistency | Constructor and injection styles differ per package — positional mega-signatures, variadic optional deps, "nil → feature disabled", post-construction setters | Confirmed |
| 🟨 Partial | [ARC-013](ARC-013-god-files-and-functions.md) | 🟡 Medium | Maintainability | God files and god functions — 12 files over 1,000 lines, 91 functions over 100 lines, 63 over cyclomatic complexity 20 | Confirmed |
| 🟨 Partial | [ARC-014](ARC-014-background-workers-have-four-lifecycle-styles.md) | 🟡 Medium | Architecture | Background workers have four lifecycle styles, and some are started during wiring with `context.Background()` | Confirmed |
| 🟨 Partial | [ARC-015](ARC-015-contributing-docs-contradict-each-other-and-the-code.md) | 🟡 Medium | Consistency | The canonical-pattern docs contradict each other and the code, so there is no single pattern to follow | Confirmed |
| 🟨 Partial | [ARC-016](ARC-016-architecture-rules-are-prose-only-nothing-enforces-them.md) | 🟡 Medium | Architecture | Architecture rules are prose only — nothing in CI enforces layering, boundaries, size, globals or dead code | Confirmed |
| 🟨 Partial | [ARC-017](ARC-017-web-apps-duplicate-and-diverge-on-data-access-patterns.md) | 🟡 Medium | Consistency | Web apps — console and identity are two diverging copies of one frontend platform, with three API-service styles and two data-access styles | Confirmed |
| 🟨 Partial | [ARC-018](ARC-018-dead-code-and-suppressed-unused-warnings.md) | ⚪ Low | Tech debt | Dead code — 75 unreachable functions (excluding build-tagged webui) and 9 `lint:ignore U1000` suppressions, including an unwired OIDC back-channel logout sender | Confirmed |
| 🟨 Partial | [ARC-019](ARC-019-file-role-naming-and-test-layout-drift.md) | ⚪ Low | Consistency | File-role, naming and test-layout conventions drift package by package | Confirmed |
| 🟨 Partial | [ARC-020](ARC-020-config-reads-and-magic-strings-deep-in-domain-code.md) | ⚪ Low | Consistency | Configuration is read from globals and env deep inside domain code, and magic strings stand in for constants | Confirmed |
| 🟨 Partial | [ARC-021](ARC-021-narrative-history-comments-instead-of-adrs.md) | ⚪ Low | Maintainability | Decisions and incident history are written as long narrative comments in code, with no ADRs — some have already gone stale | Confirmed |
<!-- index:end -->

**Method.** All of this was read-only. It used `go build`, `go vet`, `go list` import graphs, `deadcode ./cmd/server`, a scratch depguard config run with `golangci-lint` from `/tmp`, and AST/grep scans. `internal/platform/jwt/token_type.go` was never opened. The uncommitted working tree was audited as-is.

**Cross-area tickets these classes explain (not re-ticketed here):**
- AUN-001, AUN-002, AUN-003 — guard drift (ARC-001)
- IAM-001, IDP-002, TEN-010, IAM-020 — guard and transport drift (ARC-001, ARC-006)
- PLT-013 — audit gaps (ARC-002)
- TOK-013, PLT-012 — globals (ARC-003)
- TOK-018, OAU-015 — error contract (ARC-007)
- PLT-021, PLT-015 — workers (ARC-014)
- OAU-021 — the back-channel sender exists but is dead code (ARC-018)
