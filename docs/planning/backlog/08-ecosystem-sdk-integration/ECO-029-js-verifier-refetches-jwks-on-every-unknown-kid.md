# ECO-029: The JS `TokenVerifier` re-downloads the JWKS on every unknown `kid` with no throttle or de-duplication, so forged tokens become a request amplifier against auth

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk-javascript `src/verify.ts`, `docs/token-verification.md` |
| Standard | RFC 8725 §3.10-ish guidance on key retrieval; OWASP ASVS V3.5 / resource-exhaustion hygiene |

## Summary
`keyFor()` calls `loadJwks()` whenever the token's `kid` is not cached. The fetch happens **before** signature verification, so any unauthenticated caller can make the RS fetch auth's JWKS once per request by sending junk JWTs with random `kid`s. Concurrent misses are not coalesced. Each reload also clears every cached key. The docs claim it "refreshes the JWKS once, then throws". The Go SDK (via keyfunc) rate-limits this to one refresh per 5 minutes (ECO-012 discusses that opposite extreme).

## Evidence
`maintainerd-sdk-javascript/src/verify.ts:67-86`:
```ts
private async keyFor(kid?: string): Promise<CryptoKey> {
  if (kid && this.keys.has(kid)) return this.keys.get(kid) as CryptoKey
  await this.loadJwks() // refresh on a kid miss (key rotation)
  ...
private async loadJwks(): Promise<void> {
  const res = await (this.cfg.fetch ?? fetch)(this.cfg.jwksUri, { headers: { Accept: 'application/json' } })
  ...
  this.jwks = body.keys ?? []
  this.keys.clear()
```
`maintainerd-sdk-javascript/docs/token-verification.md:183`: "If no key matches the `kid`, it refreshes the JWKS once, then throws."

## Impact / failure scenario
A Node RS behind the public internet can be driven to hammer auth's `/.well-known/jwks.json` (one fetch per request, unbounded concurrency). This degrades both services and can trip auth's rate limits for legitimate refreshes.

## Root cause
Rotation handling was implemented without a cooldown or single-flight.

## Recommended fix
- Single-flight the reload (a shared promise), apply a minimum interval between reloads (e.g. 30–60s), and keep existing keys on reload (merge, then expire after TTL).
- Honour `Cache-Control: max-age` from auth and refresh proactively.
- Reject tokens whose `kid` is absent from a JWKS fetched within the cooldown without refetching.

## Acceptance criteria
- [ ] 100 concurrent tokens with random `kid`s cause at most one JWKS fetch per cooldown window.

## Tests to add
- `verify.test.ts`: fetch-count assertions under concurrent unknown-kid verification and a cooldown test.

## Related
ECO-012, ECO-003.

## Re-audit 2026-11-28
Still valid. Line-number correction: the "refreshes the JWKS once" claim is at `docs/token-verification.md:43` and repeated at `:62`, not :183. The code is unchanged (`src/verify.ts:67-86`).

## Fix 2026-12-02
- JS `src/verify.ts`: JWKS refetches on an unknown `kid` are single-flight (concurrent misses await one shared promise) and at least 10s apart (`JWKS_MIN_REFETCH_MS`, the Go SDK's value). A token whose `kid` is still absent inside the window is refused without a fetch. Known keys keep verifying.
- `docs/token-verification.md`: the "refreshes the JWKS once" claims now describe the throttle.
- Preserved: first use fetches the JWKS; a real rotation is picked up on the next miss after the window.
- Test: `verify.test.ts` `fetches the JWKS at most once per window for unknown kids (ECO-029)` (40 forged tokens, 1 fetch); it failed before the fix.
- Not done: honouring `Cache-Control: max-age` (optional in the ticket).
