# PLT-028: Signed-URL HMAC covers an ambiguous `k=v&k=v` string with no path/purpose binding, and accepts any non-empty key

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/signedurl/signedurl.go` |
| Standard | OWASP ASVS V6.2.x / V3.x (tamper-proof tokens), CWE-347, CWE-345 |

## Summary
`computeSignature` sorts keys and concatenates `key=value&` **without escaping** keys or values, and it signs only the query parameters. The base URL, path and purpose are not part of the MAC. That has three consequences: (a) distinct parameter sets can produce identical MAC input (for example `{a:"1&b=2"}` and `{a:"1", b:"2"}`); (b) a link minted for one endpoint (reset password: `token`, `client_id`, `expires`) validates on any other endpoint that calls `ValidateSignedURL` and reads the same parameter names (magic-link, register-invite, login); (c) `NewSigner` accepts a 1-byte `HMAC_SECRET_KEY`. Today's minted parameters are random tokens plus IDs, and each consumer looks up its token in a purpose-specific way, so no practical exploit was found. The primitive is fragile for future use.

## Evidence
`signedurl.go:221-245`:
```go
for _, k := range keys {
    sb.WriteString(k)
    sb.WriteString("=")
    sb.WriteString(values.Get(k))
    sb.WriteString("&")
}
data := strings.TrimRight(sb.String(), "&")
mac := hmac.New(sha256.New, s.secret)
```
`signedurl.go:118-135`: `baseURL` is only prefixed to the output and is not signed.
`signedurl.go:63-70`: `if len(secret) == 0 { return nil, … }` is the only key check.
Consumers sharing parameter names: `internal/authn/handler_reset_password.go:50-70`, `handler_magic_link.go:142`, `handler_register.go:167`, `validation_login.go:46`.

## Impact / failure scenario
Low today. A future signed link that includes a user-controlled value (redirect, email, state) becomes forgeable by parameter splitting. Cross-endpoint replay becomes meaningful as soon as two consumers trust the same parameter for different purposes. A short HMAC key weakens every link.

## Root cause
Ad-hoc canonicalisation, and a generic signer with no domain separation.

## Recommended fix
- MAC over `purpose || "\n" || path || "\n" || canonical(values)`, where `canonical` uses `url.Values.Encode()` (escaped, sorted) excluding `sig`. Add an explicit `purpose` argument (`reset`, `magic_link`, `invite`, …) checked by each validator.
- Require `HMAC_SECRET_KEY` ≥ 32 bytes at `config.Init`.
- Version the format (`v=2`) so old links fail closed after the change.

## Acceptance criteria
- [ ] A reset link presented to the magic-link verify endpoint fails signature validation.
- [ ] `{a:"1&b=2"}` and `{a:"1",b:"2"}` produce different signatures.
- [ ] Startup rejects an `HMAC_SECRET_KEY` shorter than 32 bytes.

## Tests to add
- `signedurl_test.go`: ambiguity, purpose binding and key-length cases.

## Related
- 03-authn-mfa-sessions (reset/magic-link token lookup is the real defence; confirm it is type-scoped).

## Fix 2026-11-28 (second pass)
Partial, commit `e925bc2f`.
- Canonical form: `computeSignature` signs `url.Values.Encode()` of every parameter except `sig` (sorted, keys and values percent-encoded, all values of a key). `{a:"1&b=2"}` and `{a:"1",b:"2"}` no longer share a MAC. Test `TestComputeSignature_DistinctParamSetsDiffer` failed on the old code.
- Key strength: `config.Init` refuses an `HMAC_SECRET_KEY` shorter than 32 bytes after `base64:` decoding; quickstart's `setup.sh` already generates 32 random bytes. Test `TestInit/short_HMAC_SECRET_KEY`; two config fixtures moved to 32-byte keys.
- Links signed before the change stop validating. They live an hour at most (reset, magic link) or for the invite TTL.
Left: purpose and path binding. The MAC still covers only the query, so a reset link's parameters would validate on another `ValidateSignedURL` consumer that reads the same names. The fix needs a purpose argument at all 8 call sites (`authn` reset, magic link, login ticket, register/login validation; `invite`). Those are the authn fixer's files. The type-scoped token lookup in each consumer remains the real defence.

## Fix 2026-11-28 (sweep)
Commit `20e12edb`. Purpose binding: `GenerateSignedURL` and `ValidateSignedURL` take a purpose (`signedurl.PurposeResetPassword`, `PurposeMagicLink`, `PurposeInvite`). The MAC covers `"maintainerd-signed-url/v2\n" + purpose + "\n" + <canonical query>`; the purpose is not in the URL, so a link signed for one flow fails the signature check on every other flow, whatever parameter names they share. An empty purpose is refused.
- Call sites: forgot-password and the login password-change ticket sign `reset_password` (both consumed by `/reset-password`), magic link signs and validates `magic_link`, invite create/resend sign `invite` and `/register/invite` validates it.
- `LoginQueryDTO.ValidateSignedURL` and `RegisterInviteQueryDTO.ValidateSignedURL` had no production caller (the handlers call `signedurl` directly) and are removed with their tests.
- Behaviour change: links issued before the deploy stop validating (reset/magic links live 1 h; outstanding invites must be resent).
- Test: `TestValidateSignedURL_RejectsOtherPurpose` (a reset link fails as magic_link and invite; did not build on the old API). The signedurl, authn and invite packages pass.
