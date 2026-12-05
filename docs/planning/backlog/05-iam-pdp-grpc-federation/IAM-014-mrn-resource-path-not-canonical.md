# IAM-014: MRN resource paths accept non-canonical forms (`..`, `.`, `//`, percent-escapes, unnormalised Unicode, uppercase scheme) while grants match by string prefix

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/mrn/mrn.go`, `internal/iam/policy_evaluator.go` |
| Standard | CWE-22 / CWE-41 (path equivalence); CWE-176 (Unicode); OWASP ASVS 4.0.3 V12.3.1 |

## Summary
`mrn.Parse` is documented as "strict and fail-closed ... so there is exactly one spelling" for the tenant, project and service segments. The fifth segment (resource-path) only rejects empty values, `*`, a leading `/`, invalid UTF-8 and unprintable runes. Path matching is a raw `strings.HasPrefix`. Many spellings of the same object therefore exist, and prefix grants and denies cover only one of them. Separately, `IsMRN` is case-sensitive: `MRN:storage:...` drops out of the MRN wall into legacy glob matching, where MRN-form denies cannot apply.

## Evidence
`internal/platform/mrn/mrn.go:205-224`
```go
if path == "" { return errors.New("resource-path is required") }
if strings.ContainsRune(path, '*') { ... }
if strings.HasPrefix(path, "/") { ... }
if !utf8.ValidString(path) { ... }
for _, r := range path { if !unicode.IsPrint(r) { ... } }
return nil
```
`mrn.go:254-262`
```go
if strings.HasSuffix(pattern, "*") {
    return strings.HasPrefix(value, pattern[:len(pattern)-1])
}
```
`IsMRN` is prefix- and case-sensitive (`mrn.go:56-58`). Uppercase falls through to the legacy matcher (`policy_evaluator.go:146-153`). `mrn_test.go` has no traversal or normalisation cases.

Examples that parse and match today:
- An allow on `mrn:storage:acme::bucket/public/*` matches `mrn:storage:acme::bucket/public/../private/key`.
- A deny on `mrn:storage:acme::bucket/secret/*` does **not** match `mrn:storage:acme::bucket//secret/x`, `bucket/./secret/x`, `bucket/%73ecret/x` or the NFD spelling of an accented key.

## Impact / failure scenario
A resource server (storage, secret) that normalises or URL-decodes the path *after* asking the PDP authorises one object and serves another. That is a deny bypass or traversal across prefixes. This is the classic S3/ABAC canonicalisation pitfall, and since MRNs are positioned as the platform's tenant-isolation boundary, ambiguity here is costly.

## Root cause
Canonical-form rules were applied to name segments but not to the free-form path.

## Recommended fix
- Reject `.`/`..` path segments, empty segments (`//`), a trailing `/` (or define it), `%` escapes, and backslashes. Require Unicode NFC (reject non-NFC instead of normalising). Optionally restrict to a documented charset per resource type.
- Treat `IsMRN` case-insensitively (`strings.EqualFold(s[:4], "mrn:")`) and reject non-lowercase schemes, so `MRN:` cannot bypass the wall.
- Document that a resource server must pass the exact canonical MRN it will act on.

## Acceptance criteria
- [ ] `Parse`/`ParsePattern` reject the traversal, empty-segment, percent-escape and non-NFC cases above.
- [ ] `MRN:`-prefixed resources are refused, not evaluated as legacy.

## Tests to add
- `mrn_test.go`: table of rejected spellings. Uppercase scheme → error.
- `policy_evaluator_test.go`: a deny on `bucket/secret/*` cannot be evaded by any of the alternate spellings (they are rejected as malformed).

## Related
IAM-010, IAM-015. Area 08 (SDK MRN builders should emit canonical form).

## Fix 2026-11-28
Commit bbe0ff4c. `mrn.Parse`/`ParsePattern` refuse `.`/`..` segments, empty segments (`//`), `%` escapes, backslashes and non-NFC paths. A trailing `/` is allowed, and the partial last segment of a trailing-wildcard pattern may be `.`. `IsMRN` ignores case, so `MRN:`/`Mrn:` claim the scheme and are refused by the parser instead of falling back to legacy glob matching. `golang.org/x/text` (already in the module graph) is now a direct dependency (`go.mod`).
- Tests: `TestParse_NonCanonicalRejected`, `TestEvaluate_DenyNotEvadedByNonCanonicalMRN`, and `TestIsMRN` (updated: the upper-case scheme now claims MRN). They fail on the old `mrn.go` (overlay).
