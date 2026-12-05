# OAU-034: Dynamic Client Registration applies weaker redirect-URI rules than the console and writes the client non-transactionally

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_register.go`, `internal/oauth/routes.go` (comment) |
| Standard | RFC 7591 §2 / §3.2.2 / §5, OIDC Core §3.1.2.1 (no fragment), RFC 9700 §4.1.3, RFC 8252 §7 |

## Summary
DCR only runs the dangerous-scheme deny-list (`security.ValidateRedirectURI`) on `redirect_uris`; the console uses `ValidateRegisteredRedirectURI`, which also requires an absolute URI, https (http only on loopback), no fragment, no embedded credentials, and reverse-domain custom schemes only for mobile clients. A DCR caller can therefore register `http://app.example.com/cb`, URIs with fragments, or `myapp:/cb` for a web client. The client row and its URIs are written without a transaction and URI insert errors are swallowed, so a "successful" registration can produce a client with no redirect URIs. DCR also stores an AES-recoverable copy of every secret, which the console path deliberately limits to `client_secret_jwt` clients.

## Evidence
`internal/oauth/service_register.go:122-136`:
```go
if err := security.ValidateRedirectURI(safeURI); err != nil {
    return nil, apperror.NewOAuthInvalidRequest("redirect_uri uses a forbidden scheme: " + safeURI)
}
```
vs. `internal/client/redirect_match.go:95-140` (`ValidateRegisteredRedirectURI`, used by the console at `internal/client/service_client.go:1524,1631`). `internal/oauth/service_register.go:221-239` — `clientRepo.Create` then a loop of `clientURIRepo.Create` whose errors only `span.RecordError`. `:186-203` — `SecretEncrypted` always set; compare `internal/client/service_client.go:979` ("Only client_secret_jwt needs a reversible copy"). `internal/oauth/routes.go:156-163` claims DCR "validates redirect schemes".

## Impact / failure scenario
An operator token with `client:create` (or a compromised automation credential) registers a client whose redirect URI is plain http on a routable host → codes travel in clear text; or a client silently missing its redirect URIs. Risk is bounded because DCR is control-plane only and permission-gated.

## Root cause
DCR predates the registration-time redirect validator and was not migrated to it.

## Recommended fix
Call `clientpkg.ValidateRegisteredRedirectURI(clientType, uri)` for every URI; wrap client + URI (+ IdP connection, OAU-028) creation in one transaction and fail on any insert error; only store `SecretEncrypted` for `client_secret_jwt`; return `invalid_redirect_uri` / `invalid_client_metadata` (RFC 7591 §3.2.2) instead of `invalid_request`.

## Acceptance criteria
- [ ] DCR rejects http (non-loopback), fragment, userinfo and non-mobile custom-scheme redirect URIs with `invalid_redirect_uri`.
- [ ] A failing URI insert rolls back the client.
- [ ] Non-`client_secret_jwt` DCR clients have no reversible secret stored.

## Tests to add
- Table-driven DCR tests mirroring the console redirect validation tests; transactional rollback test.

## Related
OAU-028, OAU-024. Area 04 (client registration rules).

## Fix 2026-11-28
- DCR runs `clientpkg.ValidateRegisteredRedirectURI(clientType, uri)` and answers `invalid_redirect_uri` (RFC 7591 §3.2.2). Client type is derived before the check.
- Client + redirect URIs are created in one transaction; a failing URI insert fails the registration (`server_error`).
- Only `client_secret_jwt` clients keep `SecretEncrypted`.
- Tests: `TestRegister_RedirectURIsAndSecrets` (failed before the fix); register tests now use a sqlmock DB (`registerTxDB`), and three existing cases were updated to the new contract.
- IdP connection inside the same transaction (OAU-028 / TEN-013) is not part of this fix.
