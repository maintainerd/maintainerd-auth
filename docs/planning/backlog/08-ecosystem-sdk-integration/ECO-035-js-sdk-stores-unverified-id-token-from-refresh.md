# ECO-035: The JS SDK stores and trusts the ID token returned by a refresh without any validation

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk-javascript `src/oauth.ts` (`refresh`, `storeProfileFromIdToken`, `logout`) |
| Standard | OIDC Core §12.2 (a refreshed ID token's `iss`, `sub` and `aud` MUST match the original; `auth_time`, `nonce` rules) |
| Found | Re-audit 2026-11-28 |

## Summary
On login, `handleCallback` fully verifies the ID token: signature, `iss`, `aud`, `exp` and `nonce`. On refresh, the ID token in the response is saved as-is. The profile shown in the UI is decoded from it without a signature or claim check. That same token is later sent as `id_token_hint` on logout. OIDC Core §12.2 requires the refreshed ID token's `iss`/`sub`/`aud` to match the original, and the SDK never checks them.

## Evidence
- `maintainerd-sdk-javascript/src/oauth.ts:170-173` (login path): `verifyIdToken(tokens.id_token, tx.nonce)` runs before `storeProfileFromIdToken`.
- `oauth.ts:250-270` (refresh path): `id_token: raw.id_token` is stored, then `this.storeProfileFromIdToken(tokens.id_token)` runs with no verification.
- `oauth.ts:293-297` / `:300-308`: the profile comes from `decodeJwtPayload`, which is base64 decoding only.
- `oauth.ts:243`: the stored `id_token` becomes `id_token_hint` on logout.

## Impact / failure scenario
The response comes over TLS from the configured token endpoint, so exploitation needs a compromised or misconfigured endpoint (for example, a wrong `issuer` per ECO-025, or a proxy). In that case the UI would show another identity's name and email, and logout would send a foreign hint. The risk is low, but it breaks the "ID token is fully verified" promise in `docs/browser-auth.md` and `docs/security.md`.

## Root cause
Verification was attached to the callback only. The refresh path re-used the profile helper without it.

## Recommended fix
Keeps the current refresh behaviour, rotation handling and storage.
- On refresh, when an `id_token` is returned, verify it with the same `TokenVerifier` (signature, `iss`, `aud = clientId`, `exp`). Also check that `sub` equals the stored ID token's `sub`. Do not require `nonce` (§12.2). On mismatch, keep the old ID token and profile, and surface an error.

## Acceptance criteria
- [ ] A refresh response whose `id_token` has a bad signature, a different `sub`, or a different `aud` does not change the stored profile or `id_token`.
- [ ] A valid refreshed ID token still updates the profile.

## Tests to add
- `oauth.test.ts`: refresh returning a tampered ID token, an ID token for another `sub`, and a valid one.

## Related
ECO-013 (refresh error handling), ECO-025, ECO-030.

## Fix 2026-11-28
- JS `src/oauth.ts`: on refresh, a returned `id_token` is verified with `TokenVerifier.verifyIdToken` (signature, iss, aud = clientId, exp, `token_type`), and its `sub` must equal the stored ID token's `sub` (no nonce, §12.2). If either check fails, the old `id_token` and profile are kept. When `verifyIdToken: false`, the behaviour is as before.
- Test: `oauth.test.ts` `keeps the stored id_token and profile when a refreshed one fails verification` (other sub, tampered, then valid). It failed before the fix. Existing ID-token test payloads gained `token_type: 'id_token'`, which is what auth mints.
- Not done: surfacing an error to the app on a rejected refreshed ID token (it is silently kept old).
