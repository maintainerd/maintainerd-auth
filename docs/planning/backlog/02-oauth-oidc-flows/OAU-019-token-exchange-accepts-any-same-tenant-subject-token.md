# OAU-019: Token exchange accepts any same-tenant access token as subject_token regardless of who it was issued to, and re-issues it with a fresh lifetime

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token_exchange.go` (`Exchange`, `assertSameTenantToken`) |
| Standard | RFC 8693 §2.1, §5 (AS must decide whether the client may exchange the presented token), RFC 9700 §4.10 (audience restriction) |

## Summary
Any client holding the token-exchange grant can present **any** access token from its tenant as `subject_token` — including a token issued to a different client and addressed to a different audience — and receive a new access token for the same subject, addressed to itself or to any API it is granted, with a full new TTL and the original `sid`. The only binding checks are signature, `provider_id` (tenant), scope subset and the requester's own `client_apis`. There is no check that the subject token was issued to, or addressed to, the requesting client, and no cap of the new token's `exp` at the subject token's `exp`; exchanges can be chained indefinitely while the session lives.

## Evidence
`internal/oauth/service_token_exchange.go` `Exchange` (`:81-245`, comments stripped):
```go
claims, err := oauthTokenExchangeValidateTokenWithContext(ctx, req.SubjectToken)
...
if oerr := assertSameTenantToken(claims, client); oerr != nil { ... }
...
audience, oerr := resolveRequestedAudience(s.db, client, req.Audience, req.Resource)
if audience == "" { audience = clientIdentifier }
```
`assertSameTenantToken` (`:335-341`) compares only `provider_id`. The subject's `client_id`/`aud` claims are never compared with the requester (the actor token *is* bound to the requester, `:316-321`, but the subject is not). `accessTokenOpts` (`oauthAccessTokenOptions`) sets a fresh TTL; `sid` is copied when present.

## Impact / failure scenario
Client X (granted token-exchange by an operator, e.g. a backend that also acts as a resource server) receives user U's token minted for client Y (or captures one from logs). X exchanges it → new token for U with `aud=X`'s API and a fresh 15-minute (or tenant-configured) lifetime; repeating every few minutes yields indefinite impersonation of U without U ever having authorized X.

## Root cause
Tenant membership is used as the sole authorization for exchange; RFC 8693 leaves the policy to the AS and none was defined.

## Recommended fix
- Require the subject token to be addressed to the requesting client (`aud` == client identifier, or `aud` is an API the requester serves) unless an explicit exchange policy allows it (e.g. `client_token_exchange_policies(requester_client_id, subject_client_id)`).
- Cap the new token's `exp` at the subject token's `exp` (or a short policy max) to prevent lifetime laundering.
- Record subject `client_id`, `sub`, and actor in `oauth_token_exchanges` for audit (currently only `ActorClientID`).

## Acceptance criteria
- [ ] Exchanging a token whose `aud`/`client_id` is unrelated to the requester → `invalid_grant` (or `invalid_target`) unless a policy allows it.
- [ ] The exchanged token never outlives the subject token.
- [ ] Audit rows identify subject client and user.

## Tests to add
- Subject token for client Y presented by client X → refused; allowed when policy row exists.
- `exp` cap assertion.

## Related
Area 05 (IAM policy for token exchange), area 01 (token audience validation).

## Fix 2026-11-28
- The subject token must be the requester's own: its `client_id` or `aud` is the requester, or its `aud` is an API of the service the requester is linked to (`apis.service_id = clients.service_id`). Otherwise `invalid_grant` (`subjectTokenAddressedTo`).
- The exchanged token's TTL is capped at the subject token's remaining lifetime (`expires_in` too).
- The audit row now records subject/requested token types, scope and IP. Subject user/client ids are not resolved.
- Tests: `TestTokenExchange_SubjectTokenMustBeTheRequesters/*` (both failed before the fix). A client with no identifier now gets `invalid_grant` (test updated).

## Fix 2026-11-28 (sweep)
- Not changed. Subject user/client ids in the exchange audit row and an exchange policy table need a schema change (migrations are another fixer's area this sweep).

## Fix 2026-11-28 (sweep 4)
- The exchange audit row (`oauth_token_exchanges`) now fills the columns that existed and were never written: `subject_client_id` (the subject token's `client_id`, same tenant only), `subject_user_id` (resolved from the subject `sub` at that client) and `issued_jti`. Best-effort: a lookup miss leaves the column empty and never fails the exchange.
- Exchange policy table: not added. Decision (Keycloak standard token exchange v2 parity): the requester may exchange only a token issued to it or addressed to it / to an API of its service (done earlier), plus the per-client `token-exchange` grant — that is the policy; a separate table would duplicate it.
- Test: `TestTokenExchange_AuditRecordsSubject` (fails on the old code: helpers did not exist).
