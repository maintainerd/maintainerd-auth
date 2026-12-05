# AUN-019: /logout acts on an unsigned access-token cookie — anyone can end a known session and write denylist/revocation rows

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/handler_login.go`, `internal/authn/service_login.go` |
| Standard | OWASP ASVS v4 V3.3.1 / V3.5.x (session termination must be bound to the session holder); OIDC RP-Initiated Logout §2 (id_token_hint must be validated) |
| Found | Re-audit 2026-11-28 |

## Summary
`POST /api/v1/logout` is unauthenticated (it must work with an expired cookie). It reads the `access_token` cookie and parses it with `ParseUnverified` — no signature check — then (1) denylists the claimed `jti` in Redis for a TTL derived from the claimed `exp`, (2) writes a row into the DB revocation store for the claimed `tenant_id`, and (3) revokes the session named by the claimed `sid` for the user resolved from the claimed `sub` + `client_id`. A caller sets their own cookie, so every one of those values is attacker-chosen.

## Evidence
- Cookie read: `internal/authn/handler_login.go:352-355`, `extractAccessToken` `:371-378`.
- No signature check: `internal/authn/service_login.go:448-452` (`parser.ParseUnverified`).
- Redis denylist with attacker TTL: `service_login.go:455`, `530-546`, `548-567`.
- DB revocation row for any tenant UUID: `service_login.go:463`, `590-617`.
- Session revoke from unsigned `sub`/`client_id`/`sid`: `service_login.go:482-509`; that also revokes the session's refresh credentials (`internal/authn/service_session.go:88-121`).
- Route mounted without auth or CSRF: `internal/authn/routes.go:96-97` (only the 10/min/IP group limiter).

## Impact / failure scenario
- `sub`, `client_id`/`aud` and `sid` are all in the ID token every relying party receives. Any RP, or anyone who sees an ID token (logs, browser history of an implicit/front-channel flow), can sign the user out of that session at will.
- Unbounded writes: each request can add a Redis key and a revocation row living until a far-future `exp`.

## Root cause
Logout needed to accept expired tokens, and "accept expired" was implemented as "skip all verification".

## Recommended fix
Verify the signature (and issuer) with the normal validator while allowing an expired `exp`; act on `jti`/`sid` only when that succeeds. Keeps: logout working with an expired cookie, cookies always cleared, per-session (not global) revocation, the `forget_device` option, and best-effort DB revocation.

## Acceptance criteria
- [ ] A forged/unsigned cookie causes no denylist write, no revocation row and no session revoke, but the response still clears cookies.
- [ ] A genuine expired cookie still revokes its session.

## Tests to add
- `internal/authn/service_logout_test.go`: unsigned token with a real victim's `sub`/`sid` → session untouched.
- Same file: expired but correctly signed token → session revoked.

## Related
- AUN-012 — the same route is outside CSRF.

## Fix 2026-11-28
- `Logout` now calls `logoutTokenClaims`, which verifies the cookie's RS256/PS256 signature against this server's current and retiring keys (`platformjwt.GetAllPublicKeys`) and requires an access-token `token_type`. Time claims are deliberately not validated, so an expired genuine cookie still logs out. A forged/unsigned/foreign-key token is ignored: no denylist write, no revocation row, no session revoke. The handler still clears cookies.
- Preserved: per-session revocation, `forget_device`, best-effort DB revocation.
- Not checked: `iss` (the allowlist helper is unexported in `platform/jwt`, outside this scope); a valid signature already proves this server minted it.
- Tests: `TestLoginService_Logout_RequiresServerSignature` (forged case failed before the fix); existing logout tests now sign with a real server key.
