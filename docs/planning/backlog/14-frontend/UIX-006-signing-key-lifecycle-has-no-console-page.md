# UIX-006: The signing-key lifecycle (list, rotate, retire, mark compromised) has no console page

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Feature gap · Parity |
| Severity | Medium |
| Confidence | Confirmed |
| Mode | Console (root tenant only) |
| Component | new `web/console/src/pages/security/signing-keys/*`, `services/api/signing-keys/*`, `hooks/useSigningKeys.ts`; backend `internal/oauth/routes.go:289-301` |
| Standard | Keycloak realm Keys tab (active, passive, disabled; rotate by adding a provider); NIST SP 800-57 key states |
| Found | Frontend audit 2026-12-03 |

## Summary
TOK-003/004/021 and PLT-017 made `signing_keys` the shared key set, with `GET /oauth/signing-keys`, `POST /oauth/signing-keys/rotate`, `POST /oauth/signing-keys/{kid}/retire` and `POST /oauth/signing-keys/{kid}/compromise`, root tenant only (`RequireRootTenant`), permission `security:rotate-keys`, step-up on every write. The console has no page, hook or service for any of it. During a key-compromise incident the operator must find the routes and curl them with an elevated credential.

## Evidence
- Routes: `internal/oauth/routes.go:289-301`.
- Console: `grep -ri "signing-key\|signing_key" web/console/src` → nothing.

## Impact
The one action that must be fast and correct under pressure (disown a leaked key) has no UI, no confirmation, and no view of which key is signing.

## Recommended fix
1. Page `Security → Signing keys`, visible only on the root tenant to holders of `security:rotate-keys` (UIX-009). Table: `kid`, algorithm, state (signing / verifying / retired / compromised), created, retired/compromised at, "from env" marker (`key_encryption_key_id='env'`).
2. Actions with confirmations that explain the effect:
   - Rotate: "a new key signs from now; the current key keeps verifying."
   - Retire (not offered for the signing key; the backend refuses it): "tokens signed by this key stop verifying."
   - Mark compromised (destructive, type-the-kid to confirm): "this key stops signing and verifying everywhere within a minute; every token it signed becomes invalid; if it was signing, a new key is rotated in."
3. After each action, refetch and show that other replicas converge within the sync interval (one minute).
4. All writes go through the step-up path (UIX-002).

Preserves: backend semantics and guards; nothing is decided in the browser.

## Acceptance criteria
- [ ] Root IT with the permission sees the key list and can rotate, retire and mark compromised, each behind step-up and a confirmation.
- [ ] Regular tenants and admins without the permission see no menu entry.
- [ ] The signing key cannot be retired from the UI.

## Tests to add
- `SigningKeysPage.test.tsx`: states render; retire hidden for the signing key; compromise requires typing the kid.
- `useSigningKeys.test.ts`: mutations invalidate the list.

## Related
TOK-003, TOK-004, TOK-021, PLT-017, MTN-004, UIX-009, UIX-002.

## Fix 2026-12-04
- New Security → "Signing Keys" tab (`pages/security/keys/SigningKeysPanel.tsx`), shown only on the root tenant to holders of `security:rotate-keys` (the `/security/keys` rule in `lib/access.ts`). Service `services/api/signing-keys`, hooks `hooks/useSigningKeys.ts` (every write invalidates the list).
- Lists the active keys (kid, algorithm, created, expiry) labelled Signing / Verifying. Rotate, retire and mark compromised each sit behind a confirmation that states the effect and that other servers follow within about a minute; mark compromised requires typing the kid; retire is not offered for the signing key. All writes go through the step-up interceptor (UIX-002).
- Backend: `SigningKeyResponseDTO.signing` (= `kid == jwt.ActiveKID()`), test `TestKeyRotationService_DisownedKeyStopsEverywhere/ListKeys_marks_the_signing_key`. No route change.
- Not shown: retired/compromised history (the list endpoint returns active keys only) and the "from env" marker (not in the DTO).
- Tests: `SigningKeysPanel.test.tsx` (labels, no retire on the signer, rotate refetches, compromise needs the kid), `lib/access.test.ts` (root-only, permission).
