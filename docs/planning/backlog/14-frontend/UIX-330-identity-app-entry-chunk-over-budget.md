# UIX-330: The hosted login app's entry chunk is over its 500 KB budget

| Field | Value |
|---|---|
| Status | ⬜ Not started |
| Type | Performance |
| Severity | Low |
| Confidence | Confirmed (`npm run build`, 2026-12-27) |
| Mode | Both |
| Component | `web/identity/vite.config.ts` |

## Summary
`web/identity/docs/performance.md` sets a budget of 500 KB raw per chunk. The app entry is 565.8 KB raw (179.3 KB gzip); the document still said 421.8 KB. The console splits `ui-vendor`, `data-vendor` and `form-vendor` out of its entry and stays under the budget at 373.7 KB. Nothing in CI checks the budget, so the growth went unnoticed.

## Acceptance criteria
- [ ] No chunk of `web/identity` is over 500 KB raw.
- [ ] CI fails when a chunk of either app goes over the budget.
