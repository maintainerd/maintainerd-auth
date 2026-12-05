# IAM-010: Policy documents are parsed leniently: unknown keys like `condition` are silently dropped, `version` is unchecked at write time, and wildcard-only patterns bypass the "*" guards

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/iam/types.go`, `internal/iam/validation_policy.go`, `internal/iam/policy_evaluator.go`, `internal/iam/service_policy.go` (in-flight file), `internal/setup/service_setup_provision.go` |
| Standard | OWASP ASVS 4.0.3 V5.1.4 (strict schema), V4.1.3; NIST SP 800-162 (ABAC policy integrity) |

## Summary
Documents are decoded with plain `json.Unmarshal` into a struct holding only `version`, `statement`, `effect`, `action` and `resource`. Every other key is discarded with no error. An author who writes an AWS-style `condition` (documented as "not implemented") gets an **unconditional** allow. Keys like `not_action`, `not_resource` and `principal` also vanish. `version` is required to be non-empty at write time, but the evaluator accepts only `"v1"`. A document saved as `"2012-10-17"` therefore makes every decision for every service it is attached to fail. Finally, the in-flight universal-resource guard and the setup `*` refusal match only the literal `"*"`, while `"**"` (and `"/*"` for gRPC method resources) is equivalent.

## Evidence
The struct has no condition, not_* or principal fields. `internal/iam/types.go:134-144`. Non-strict decode. `internal/iam/validation_policy.go:200-203`
```go
var policyDoc PolicyDocument
if err := json.Unmarshal(document, &policyDoc); err != nil {
```
`version` is only `Required` (`validation_policy.go:21-23`). The evaluator then refuses the whole decision. `internal/iam/policy_evaluator.go:61-63`
```go
if doc.Version != policyVersionV1 {
    return Decision{Allowed: false, Reason: decisionUnsupportedVersion}
}
```
`wildcardMatch("**", anything)` is true, because all split parts are empty (`policy_evaluator.go:180-196`). The in-flight guard checks only the literal. `internal/iam/service_policy.go:789-799`
```go
res := strings.TrimSpace(raw)
if res == "*" {
    ... if !isSystem { return apperror.NewValidation(... "is universal" ...) }
```
Setup's refusal is the same literal check. `internal/setup/service_setup_provision.go:984`
```go
if a == "" || a == "*" || a == "*:*" {
```
Action strings are never validated (empty, whitespace, `**`). No document size or statement-count limit exists beyond the 10 MB global body limit (`router.go:329`). Every bundle resolution unmarshals every attached document (`service_policy_bundle.go:76-88`).

## Impact / failure scenario
- An author copies `{"effect":"allow",...,"condition":{"IpAddress":...}}`. The grant applies from anywhere, with no warning.
- A tenant admin with `policy:create` and `service:policy:assign` saves `"version":"2012-10-17"` and attaches it. Every gRPC decision for that service now fails closed (self-DoS, or DoS of another team's service in the same tenant).
- A non-system tenant writes `"resource":["**"]` and gets the "universal" grant the in-flight check means to reserve for the system tenant (over legacy resources, including every gRPC method path). The orchestrator could also request `"**"` actions despite the "bare * refused" discipline.

## Root cause
The schema is enforced by a Go struct shape rather than a strict validator. The wildcard guards compare strings instead of semantics.

## Recommended fix
- Decode with `json.Decoder.DisallowUnknownFields()` (both REST and gRPC `structpb` paths) and reject case-variant duplicate keys. Return a clear "condition is not supported in v1" error.
- Validate `version == "v1"` at write time.
- Normalise patterns: collapse runs of `*`, and treat any pattern that matches everything (`^\**$`, `/*` for method resources) as universal in both the in-flight guard and `normalizeControlActions`.
- Validate action syntax (`namespace:verb[:…]` or `*`-suffix), and cap statements per document, entries per statement and document bytes (for example 64 KB).

## Acceptance criteria
- [ ] Documents with unknown keys are rejected at create and update on both transports.
- [ ] `version` other than `v1` is rejected at write time.
- [ ] `"**"`, `"***"` and `"/*"` are treated as universal and refused for non-system tenants. `"**"` actions are refused in setup.
- [ ] Size limits are enforced.

## Tests to add
- `validation_policy_test.go`: condition, not_action, principal and duplicate keys → error. Version "2012-10-17" → error.
- `service_policy_test.go`: `**` and `/*` resources from a non-system tenant → validation error.
- `setup` test: `AllowedActions: ["**"]` falls back to the defaults.

## Related
IAM-002, IAM-014 (MRN canonicalisation). Plan/auth README "Condition keys [ ]".

## Fix 2026-11-28
Commit 77091069.
- `validatePolicyDocumentStructure` decodes with `DisallowUnknownFields` (`condition`, `not_action`, `principal` and any other unknown key → validation error), requires document `version == "v1"`, requires actions to be non-empty with no whitespace, and caps a document at 64 KB, 100 statements and 100 actions/resources per statement. Both transports run this DTO validation.
- `iam.IsUniversalPattern` ("*", "**", "*:*", "/*", …) now backs the regular-tenant universal-resource guard in `enforceMRNTenantBoundary` and setup's `normalizeControlActions`.
- Bug found and fixed: the console wrote the policy ROW version ("1.0.0") into `document.version`, so every console-authored policy failed closed at evaluation. `PolicyAddOrUpdateForm.tsx` now sends `"v1"`, and its test expectation is updated (npm was not run).
- Preserved: Core's steward documents (v1, known keys only, grepped) and setup's control policy.
- Tests: `TestValidatePolicyDocumentStructure_Strict`, `TestIsUniversalPattern`, `TestPolicyService_Create_MRN…/regular_tenant_universal_spellings_refused`, and the `**` cases in `TestNormalizeControlActions`. They fail without the fix (overlay).
- Not done: rejecting case-variant duplicate keys (Go's decoder folds case).
