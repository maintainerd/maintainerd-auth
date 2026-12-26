# OAU-045: A client that rotates its signing key is refused for up to five minutes, and the cached key sets are never dropped

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (test) |
| Mode | Both |
| Component | `internal/oauth/client_jwks.go`, `internal/oauth/authentication.go` |
| Standard | OIDC Core §10.1.1 (the signer may use a new `kid` at once; the verifier re-reads `jwks_uri` for an unknown one) |

## Summary
- `private_key_jwt` with a `jwks_uri`: the key set was cached for five minutes, whatever it lacked. A client that published a new key and signed with it was refused until the entry expired, on each replica separately.
- Entries were overwritten but never removed, so the map grew with every URI ever used, up to 512 KiB each.
- The fetch ignored the request's context.

## Acceptance criteria
- [x] An assertion naming a key the cached set lacks makes the server read the set again.
- [x] An unknown `kid` costs the client's host at most one read per 30 seconds (anyone can send one).
- [x] The cache is bounded, and expired entries go first.

## Fix 2026-12-26
`clientKeySets` replaces the package-level map and HTTP client (ARC-003 row 6). It belongs to the client-authentication state every token endpoint service already shares. At most 1,000 sets are kept.

**Tests:** `TestFindClientJWK_ReadsTheKeySetAgainAfterARotation`, `TestClientKeySets_CacheIsBounded`, `TestFindClientJWK_UnwiredFailsClosed`.
