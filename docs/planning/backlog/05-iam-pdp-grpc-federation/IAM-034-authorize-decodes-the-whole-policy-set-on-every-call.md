# IAM-034: Each Authorize call fetches and JSON-decodes the whole cached policy set from Redis (~5 ms for 1,000 statements)

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Performance |
| Severity | Low |
| Confidence | Likely — latency measured on the CI stack; the cost centre is from code reading, not a profile |
| Mode | Both |
| Component | `internal/iam/service_policy_bundle.go:84-106` (`resolvePolicySet`) |
| Standard | TST-026 case 6 target: `Authorize` p95 < 5 ms with 50 policies × 20 statements |
| Found | Nightly load smoke, 2026-12-07 |

## Summary
The policy-set cache (`PDP_POLICY_CACHE_TTL`) lives in Redis as JSON. Every `Authorize` reads the generation, reads the serialised set, and `json.Unmarshal`s all of it before evaluating, so the cost of a decision grows with the size of the service's policy set even when nothing changed.

## Evidence
CI stack, `tests/load/pdp_ghz.sh` (50 policies × 20 statements on one service), gRPC over TLS on loopback, 2026-12-07:
- idle, one call at a time (100 calls): average 4.77 ms, fastest 4.72 ms;
- 8 rps for 20–30 s: p50 6.0–6.2 ms, p95 8.8–10.8 ms;
- Postgres saw 5 transactions for those 100 calls, so the time is not database work; wildcard matching (`policy_evaluator.go:198`) is a string scan.
The case 6 target (p95 < 5 ms) fails; the nightly smoke bounds it at 20 ms until this is fixed.

## Recommended fix
Profile `Authorize` first (`go test -bench` over a 1,000-statement set, or pprof on the stack). If the decode dominates, keep the parsed `resolvedPolicySet` in an in-process cache keyed by (generation, key), with Redis only carrying the generation, so a decision costs one Redis read and no decode. Preserved behaviour: cross-instance invalidation through the generation counter, `PDP_POLICY_CACHE_TTL`, deny-by-default on load errors.

## Acceptance criteria
- [ ] `Authorize` p95 < 5 ms in `pdp_ghz.sh` at the default set size; the smoke's `GHZ_P95_MS=20` is removed.

## Tests to add
- `internal/iam`: a benchmark over a 50 × 20 policy set; a test that a generation bump invalidates the in-process copy.

## Related
IAM-030 (the gRPC budget refuses the case 6 rate), TST-026 (case 6).
