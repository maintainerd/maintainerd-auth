# TST-019: No fuzz targets on the security parsers (MRN, redirect URI, JWT, SAML, scopes, DPoP proof, CORS origin, signed URL)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap · CI gate |
| Severity | Medium |
| Tier | Fuzz |
| Component | `internal/platform/mrn`, `internal/client/redirect_match.go`, `internal/client/cors_origins.go`, `internal/platform/jwt`, `internal/idp` (SAML), `internal/oauth` (scopes, `validation_*`), `internal/platform/dpop`, `internal/platform/signedurl`, `internal/platform/crypto/pkce.go` |

## Summary
Parsers and matchers on the authentication path see attacker-controlled input. Table tests only check what their authors thought of. The repo has 4 native fuzz targets:
- `FuzzRPIDFromHostname`
- `FuzzValidators`
- `FuzzLogSafe`
- `FuzzResolveTenantHost`

None of them covers a token, redirect, policy or XML parser. Go's native fuzzing runs the seed corpus on every `go test`, so even unfuzzed targets give regression value.

## Current state
- `grep -rn '^func Fuzz' internal tests` lists the 4 targets above.
- There is no `testdata/fuzz` corpus directory for any security parser, and no CI job runs `-fuzz`.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | `FuzzMRNParse(s)` | no panic; if ok, `Parse(m.String())` round-trips; `ParsePattern` never matches across a `:` boundary (`MatchPattern("mrn:a:*", "mrn:a:b:c")` style invariants) | ⬜ Todo |
| 2 | `FuzzRedirectMatch(registered, candidate)` | `MatchClientRedirectURI` ok ⇒ `registered == candidate`, OR both are http loopback IP literals differing only in port; never ok for a different `Hostname()` | ⬜ Todo |
| 3 | `FuzzValidateRegisteredRedirectURI(clientType, raw)` | ok ⇒ absolute, no fragment, no userinfo; https or loopback http, or (mobile and a dotted scheme) | ⬜ Todo |
| 4 | `FuzzValidateJWT(header, claims, sig)`, signed with the active key and unsigned | no panic; accepted ⇒ `alg ∈ {RS256, PS256}` ∧ verified ∧ required claims ∧ allow-listed `iss` ∧ not expired | ⬜ Todo |
| 5 | `FuzzSAMLResponse` (mutating a valid signed fixture; see TST-003) | accepted ⇒ the signed assertion's canonical bytes are unchanged | ⬜ Todo |
| 6 | `FuzzScopeParse` (`parseScopes`, `validateClientAllowedScopes`) | the result ⊆ allowed; no empty token; whitespace and Unicode-space variants handled consistently | ⬜ Todo |
| 7 | `FuzzDPoPProof` (`dpop.ValidateProof`) | no panic; accepted ⇒ `htm` = method, `htu` = normalised URL, `iat` within the window, `jti` unseen | ⬜ Todo |
| 8 | `FuzzNormalizeOrigin` (`client.normalizeOrigin`) | idempotent; scheme, host and port preserved; never maps two distinct sites to one origin | ⬜ Todo |
| 9 | `FuzzSignedURL` (`ValidateSignedURL`) | any single-byte mutation of a valid URL's params or signature → invalid | ⬜ Todo |
| 10 | `FuzzPKCEVerifier` (`ValidatePKCEChallenge`) | accepted ⇒ length 43–128, charset `[A-Za-z0-9-._~]`, S256 matches | ⬜ Todo |
| 11 | `FuzzWildcardMatch` (shared with TST-018) | agrees with a regexp oracle | ⬜ Todo |
| 12 | `FuzzSafeDial` (shared with TST-006) | never dials a restricted IP | ⬜ Todo |
| 13 | CI: seeds run on every PR (automatic); nightly `go test -run=^$ -fuzz=<T> -fuzztime=10m` per target, with new crashers committed as regression seeds | — | ⬜ Todo |

## Harness / tooling needed
- Native `testing.F`; corpora under each package's `testdata/fuzz/<Target>/`.
- A nightly matrix job, one target per job, with cached corpora (actions/cache keyed by target).

## Done when
- [ ] Targets 1–10 exist with meaningful seed corpora
- [ ] The nightly fuzz job is green for 7 consecutive nights

## Related
TESTING-STRATEGY §5; TST-003, TST-006, TST-007, TST-018.

## Fix 2026-11-28 (sweep 3)
Native fuzz targets with seed corpora (seeds run on every `go test`); each asserts an invariant on what is ACCEPTED, not only "no panic":
1. `FuzzMRNParse` (mrn): round-trip, one spelling per resource, no wildcard in a concrete MRN, segment-confined matching.
2. `FuzzRedirectMatch` (client): match ⇒ identical, or http loopback IP literals differing only in port; never another host.
3. `FuzzValidateRegisteredRedirectURI` (client): absolute, no fragment/userinfo, https / loopback http / dotted mobile scheme.
4. `FuzzValidateJWT` (jwt): accepted ⇒ RS256/PS256, verifies under the active key, required claims, own issuer, not expired; resource validator ⇒ access token type. Baseline must validate first.
5. `FuzzSAMLResponse` (idp): see TST-003.
6. `FuzzScopeParse` (oauth): all three splitters agree (Unicode spaces too), no empty/whitespace token, accepted ⊆ allow-list or baseline.
7. `FuzzDPoPProof` (dpop): raw headers and real-key-signed fuzzed claims; accepted ⇒ htm, htu (scheme/host/path), fresh iat, jti, and never accepted twice.
8. `FuzzNormalizeOrigin` (client): idempotent; never maps two sites to one origin.
9. `FuzzSignedURL` (signedurl): any single-byte change that changes the decoded parameters is refused; other purpose refused.
10. `FuzzPKCEVerifier` (crypto): accepted ⇒ S256, 43–128 unreserved chars, hash matches.
11. `FuzzWildcardMatch` (iam). 12. `FuzzSafeDial` (security).
Each was fuzzed 20 s locally, one at a time: clean except (8).
Case 13: `make fuzz-smoke` (FUZZTIME, default 20 s) and `.github/workflows/nightly.yml` matrix fuzzing each target (and the 4 older ones) for 10 min, uploading crashers.

**Real bug found (not fixed):** `FuzzNormalizeOrigin` found that a host-less origin such as `https://:443` normalises to `https://` (not an origin, not idempotent), and `ValidateRegisteredCORSOrigin` accepts it because the normalised value is non-empty. Low impact (no browser sends that Origin), junk at write time. Pinned by the skipped `TestValidateRegisteredCORSOrigin_RefusesHostlessOrigin`; fix: `NormalizeOrigin` returns "" when `u.Hostname()` is empty.

Left open: "green for 7 consecutive nights" (needs the nightly to run), persistent corpus caching between nightly runs (no pinned `actions/cache` SHA in the repo; crashers are uploaded as artifacts instead).

## Fix 2026-12-03
CI only. Persistent corpus: `.github/workflows/nightly.yml` fuzz job now restores `$(go env GOCACHE)/fuzz/<import path>/<target>` from the previous nightly run's `fuzz-corpus-<target>` artifact (`gh run download`, `actions: read` on that job only) and uploads it again after fuzzing (`if: always()`, 14-day retention), so each night continues from the last instead of the seeds. No new action is added (the pinned `upload-artifact` and the runner's `gh` are used); `actions/cache` was not used because no pinned SHA exists in the repo. A missing artifact (first run, expired) falls back to the seeds. Not run here (needs GitHub Actions); the YAML parses.

**Owner action:** watch the nightly and confirm seven consecutive green fuzz runs (the "green for 7 nights" criterion is time, not code). Commit any uploaded crasher under the package's `testdata/fuzz/<Target>/` with its fix.
