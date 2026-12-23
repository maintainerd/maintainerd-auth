# PLT-051: The Token settings cannot be saved with no additional claims

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-SEC-173) |
| Mode | Both |
| Component | `internal/secpolicy/types.go` (`AdditionalIDTokenClaims []string json:"…,omitempty"`), `DecodeSecuritySettingUpdateConfig` |
| Standard | Every value the form offers can be saved |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The update DTO marks the claim lists `omitempty` and treats an empty list as "not sent". Sending `{"additional_id_token_claims":[],"additional_access_token_claims":[]}` is answered 400 "config cannot be empty", and a console save that unticks every claim cannot clear them.

## Evidence
- Case C-SEC-173: `PUT /security-settings/token {"additional_id_token_claims":[],"additional_access_token_claims":[]}` → 400.

## Impact / failure scenario
A tenant that wants plain tokens (no `roles`, no `tenant_id`) cannot get them by emptying both lists; one claim has to stay.

## Recommended fix
Use pointers to slices (`*[]string`) in the update DTO so an empty list is a value, and keep nil as "not sent".

## Acceptance criteria
- [ ] An empty list is stored and the next token carries no additional claims.
- [ ] Case C-SEC-173 passes without `knownBug`.

## Tests to add
- Go: decode test for an empty list versus an absent field.
- Remove the `knownBug('PLT-051', …)` line from `web/e2e/tests/console/security/enforcement.spec.ts`.
