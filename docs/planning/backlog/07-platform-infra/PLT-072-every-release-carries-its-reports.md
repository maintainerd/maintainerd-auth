# PLT-072: A release did not say how it was tested or what the scanners found

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | docs/releases, .github/workflows |

## Problem

The release page showed what changed, but not how the release was tested, nor what became of the findings of GitHub's scanners. Somebody who has to approve the product had to ask.

## Change (owner's decision, 2026-12-28)

Every release has notes, a test report and a security report, linked from the release page and from SECURITY.md. The test cases are one list (`docs/qa/test-cases.json`) that only grows; each case names the release in which it first passed. `scripts/release/docs.mjs` writes the pages, CI checks that they are up to date, and the release job stops before building when a document, a link or a result is missing. The rules are in [docs/releases/README.md](../../../releases/README.md).
