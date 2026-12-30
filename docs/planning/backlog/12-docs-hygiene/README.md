# 12 — Documentation, code comments & code hygiene

Added in the re-audit of 2026-11-28. Covers what areas 01–11 did not: whether the docs match the code, whether comments are accurate and useful, dead or unreachable code, unclear or "gibberish" code, and whether files and packages are organized so a newcomer can find things.

**Health overview (re-audit 2026-11-28).** The feature docs are in good shape: all 649 `file:line` references in `docs/features/` resolve, every env var the code reads is documented, and Go has zero TODO/FIXME. The weak spots are the *outward-facing* documents and the leftovers around the code:
- SECURITY.md (HYG-001) and the published OpenAPI spec (HYG-002, ~62 of ~350 routes, several 404 paths) contradict the code — these are what adopters and external-host integrators read first.
- Comments mostly explain real security reasoning, but some say the opposite of the code (HYG-003; stale `iss` comment in ECO-032) and ~100 narrate history (ARC-021).
- Dead code: ARC-018 plus re-audit additions (DTOs, constants, an unused key-rotation runner); 12 audit-event types never emitted (HYG-004); ~55 dead frontend exports (HYG-006).
- Contributor entry points (README build command, tracked Copilot instructions) are broken (HYG-005). File/folder drift and god files stay in ARC-013/015/019.

<!-- index:start -->
| Status | ID | Severity | Type | Title | Confidence |
|---|---|---|---|---|---|
| ✅ Done | [HYG-001](HYG-001-security-policy-claims-contradict-code.md) | 🟡 Medium | Docs | SECURITY.md threat model and security table contradict the code and the other docs | Confirmed |
| ✅ Done | [HYG-002](HYG-002-openapi-spec-partial-and-wrong-paths.md) | 🟡 Medium | Docs | The published OpenAPI spec covers about 62 of ~350 routes and several of its paths do not exist | Confirmed |
| ✅ Done | [HYG-008](HYG-008-api-file-and-guides-differ-from-the-code.md) | 🟡 Medium | Docs | The API file and guides differ from the code | Confirmed |
| ✅ Done | [HYG-003](HYG-003-comments-and-branches-that-contradict-the-code.md) | ⚪ Low | Tech debt | Comments, a TODO and one error branch that say something the code does not do | Confirmed |
| ✅ Done | [HYG-004](HYG-004-auth-event-types-declared-but-never-emitted.md) | ⚪ Low | Tech debt | Twelve auth-event types are declared but never written, including failed client authentication | Confirmed |
| ✅ Done | [HYG-005](HYG-005-contributor-entry-docs-broken.md) | ⚪ Low | Docs | Contributor entry points are broken — README build command fails on a fresh clone and the tracked Copilot instructions point at files and rules that do not exist | Confirmed |
| ✅ Done | [HYG-006](HYG-006-frontend-dead-exports.md) | ⚪ Low | Tech debt | Console and identity SPAs export ~55 functions, hooks, service objects and types that nothing imports | Confirmed |
| ✅ Done | [HYG-007](HYG-007-control-plane-docs-and-comments-stale.md) | ⚪ Low | Docs | The control-plane docs and comments contradict the code: setup lists a removed RPC and an order that locks itself, PDP docs and OpenAPI schemas are stale, and two comments describe code that does not exist | Confirmed |
<!-- index:end -->
