# TST-003: SAML ACS (`HandleSAMLResponse`) has no tests (signature, XSW, InResponseTo, audience, conditions, IdP-initiated)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | Critical |
| Tier | Unit · Fuzz |
| Component | `internal/idp/service_saml.go` (`HandleSAMLResponse`, `ExchangeSAMLCode`), `internal/idp/saml_provider.go`, `internal/idp/handler_saml.go` |

## Summary
`HandleSAMLResponse` is the Assertion Consumer Service. It takes an unauthenticated POST, parses attacker-supplied XML, and turns a valid-looking assertion into a session for a local user. Its safety rests on four settings:
- `crewjam/saml` `ParseResponse` is called with **exactly** the request ID we issued (`service_saml.go:149`).
- `AllowIDPInitiated: false` (`saml_provider.go:243`).
- The IdP certificate is loaded from tenant config.
- RelayState is single-use.

The function is **0 % covered** and appears in tests only as a mock. A one-line regression would turn the ACS into an unauthenticated login primitive for any user of any tenant with SAML enabled: passing `nil` request IDs, flipping `AllowIDPInitiated`, loading the wrong cert, or skipping the NameID checks. XML Signature Wrapping (XSW) is the classic way such regressions are exploited, and no test exercises it.

## Current state
- `go tool cover -func`: `internal/idp/service_saml.go:113 HandleSAMLResponse 0.0%`, `:294 ExchangeSAMLCode 0.0%`, `:33 InitiateSAMLSSO 0.0%`; `handler_saml.go` `SAMLCallback`, `ExchangeSAMLCode` and `InitiateSAML` are 0 %.
- Only reference in tests: `handler_federation_test.go:111` (a mock stub).
- Adjacent code **is** well tested and can be reused as fixtures:
  - SLO signature verification: `saml_slo_test.go:141-207` (detached and enveloped, other-key, unsigned), using a `signEnveloped` helper (`saml_slo_test.go:61`).
  - RelayState single-use: `service_saml_test.go:163-186`.
  - `email_verified` not derived from presence: `service_saml_test.go:109`.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Valid SP-initiated response, signed by the configured IdP cert, `InResponseTo` = issued ID, correct `Audience`/`Recipient`/`Destination` and in-window conditions | success; `externalSub` = NameID; user resolved in the IdP's tenant; a one-time code is issued | ⬜ Todo |
| 2 | Same response, **unsigned** (no Response or Assertion signature) | 401; no user lookup or provisioning | ⬜ Todo |
| 3 | Signed by a **different** key (attacker self-signed) | 401 | ⬜ Todo |
| 4 | **XSW-1…8** variants (wrapped original signed assertion with an injected unsigned assertion; signature references a sibling ID; duplicate IDs; assertion inside `Extensions`/`Object`) | 401, or success **only** with the signed NameID, never the injected one | ⬜ Todo |
| 5 | Comment-injection NameID (`victim@x.com<!---->.evil.com`), the canonicalisation attack | resolved NameID equals the full canonical text, or rejected; never `victim@x.com` | ⬜ Todo |
| 6 | Unsolicited (IdP-initiated) response with no `InResponseTo` | 401 (`AllowIDPInitiated=false`) | ⬜ Todo |
| 7 | `InResponseTo` from a different session's AuthnRequest | 401 | ⬜ Todo |
| 8 | `Audience` ≠ our SP entity ID; `Recipient`/`Destination` ≠ our ACS URL | 401 each | ⬜ Todo |
| 9 | `NotOnOrAfter` in the past; `NotBefore` in the future (beyond the skew) | 401 each (fake clock) | ⬜ Todo |
| 10 | Replay: the same Response + RelayState posted twice | second is 401 (RelayState single-use); asserts `enforceRelayStateSingleUse` is called before any user write | ⬜ Todo |
| 11 | RelayState for IdP A carrying a Response signed by IdP B (another tenant) | 401; no cross-tenant login | ⬜ Todo |
| 12 | IdP `status != active` | 400/401; no assertion parsing is attempted | ⬜ Todo |
| 13 | Missing `Subject` / `NameID`, or empty NameID | 401 (existing branches) | ⬜ Todo |
| 14 | Encrypted assertion when the SP has no decryption key, or the wrong key | rejected | ⬜ Todo |
| 15 | `ExchangeSAMLCode`: the code is single-use, expires, and is bound to the client and redirect_uri it was issued for | second exchange fails; a cross-client exchange fails | ⬜ Todo |
| 16 | Fuzz: `FuzzSAMLResponse` mutates a valid signed Response (attribute, element and namespace mutations) | never success unless the signed element is byte-identical in its canonical form; no panic | ⬜ Todo |

## Harness / tooling needed
- H6 mock SAML IdP fixture (TESTING-STRATEGY §2): a key pair, `signEnveloped` reuse, and builders for the XSW variants. Seed the XSW corpus from public research corpora (e.g. SAML Raider XSW templates), hand-written.
- Fake clock injected into the SP (`crewjam/saml` `TimeNow`) for the conditions tests.
- `httptest` request with a form-encoded `SAMLResponse`.

## Done when
- [ ] `HandleSAMLResponse` and `ExchangeSAMLCode` are ≥ 95 % covered
- [ ] Every XSW variant in the corpus is rejected or resolves to the signed subject
- [ ] Passing `nil` instead of `[]string{rs.RequestID}`, or setting `AllowIDPInitiated: true`, fails a test (mutation)
- [ ] `FuzzSAMLResponse` runs nightly (TST-019)

## Related
SECURITY-TEST-MATRIX row 32; guard-mutation row 17; TST-005, TST-019.

## Fix 2026-11-28
Not started in this pass. `HandleSAMLResponse` needs a signed-SAML fixture (IdP key pair, a Response/Assertion builder, `signEnveloped` from `saml_slo_test.go`) before any of the cases can run. That is a harness of its own and not contained enough for this batch.

Plan:
1. Add `samlIdPFixture` in `internal/idp` test code: an RSA key and cert, IdP metadata XML for `parseSAMLConfig`, and a builder for a Response with `InResponseTo`, Audience, Recipient and conditions, signed with the existing `signEnveloped`.
2. Mint the RelayState with `newSAMLRelayState` so `verifyRelayStateForPurpose` passes, and post the form to `HandleSAMLResponse`.
3. Cases 1, 2, 3, 6, 7 first. Those catch the `ParseResponse(r, []string{rs.RequestID})` and `AllowIDPInitiated:false` mutants (guard row 17). Then XSW variants.

## Fix 2026-11-28
Tests only. Added `internal/idp/service_saml_acs_test.go` with a signed-SAML fixture: the throwaway IdP from `saml_slo_test.go`, a Response/Assertion builder, and enveloped signing with exclusive c14n. It drives the real `HandleSAMLResponse` (HTTP-POST form, real `crewjam/saml` SP from `buildSAMLServiceProvider`, real HMAC RelayState). The identity-lookup mock records the NameID the ACS resolved, checks it is looked up in the IdP's tenant and IdP, and then fails. So "accepted" is observable without wiring provisioning, and every rejection asserts 401 with no lookup.
- `TestHandleSAMLResponse_SignatureAndBinding`: valid SP-initiated, assertion-signed (case 1) and response-signed controls; unsigned (2); other key (3); NameID edited after signing; no InResponseTo / IdP-initiated (6); another request's InResponseTo (7); wrong Audience, Recipient, Destination (8); foreign Issuer; NotOnOrAfter past and NotBefore beyond skew (9); empty NameID (13); EncryptedAssertion with no SP key (14).
- `TestHandleSAMLResponse_XMLSignatureWrapping` (4, 5): injected assertion before the signed one; injected one reusing the signed ID; signed one hidden in `Extensions`; signed one nested inside the injected one; signature moved onto the injected one; NameID comment injection. Each is rejected or resolves to the signed subject, never the injected one.
- `TestHandleSAMLResponse_RelayStateGates`: same Response + RelayState twice, second 401 (10); SLO-purpose RelayState refused; tampered RelayState; RelayState for IdP A with a Response signed by another IdP's key (11); inactive IdP refused before parsing (12).
- `TestExchangeSAMLCode_SingleUse` (15, single-use part).
- Mutation check (`go test -overlay`): `ParseResponse(r, nil)`, `AllowIDPInitiated: true`, and skipping `enforceRelayStateSingleUse` each fail tests. This closes guard row 17.

**Real bug found (not fixed): RelayState single-use is not atomic.** `markSAMLMessageSeen` (`service_saml_slo.go:372`) does `GetSession`, then `SetSession`. Two concurrent posts of one captured Response + RelayState both read "unseen" and both pass, so both log in. The same helper guards SLO LogoutRequest IDs. `TestEnforceRelayStateSingleUse_ConcurrentReplay` proves it deterministically with a barrier store (expected 1 pass, got 2). It is skipped with a BUG note. Fix: an atomic set-if-absent (Redis `SET NX`) on the store.

Left open: case 15's client and redirect_uri binding (the exchange code is not bound to a client today; `ExchangeSAMLCode` takes only the code, an owner decision), case 16 (fuzz, TST-019), success-path provisioning through to a real code (needs the remaining repos wired), and the `handler_saml.go` HTTP handlers.

## Fix 2026-11-28 (sweep 3)
Tests only. Case 16: `internal/idp/service_saml_acs_fuzz_test.go` `FuzzSAMLResponse` mutates a valid signed SP-initiated Response at the byte level (overwrite, insert, delete; seeds include comment and assertion injection and a DOCTYPE) and posts it to the real `HandleSAMLResponse`. Invariant: whatever is accepted resolves the signed subject, never one the mutation introduced. It refuses to run vacuously: the unmutated baseline must be accepted first. The ACS fixture gained `newACSFixtureWithSigner` so one IdP key serves every iteration. 20 s run clean; nightly fuzzes it for 10 min.

Left open: case 15's client/redirect binding of the SAML exchange code (owner decision), success-path provisioning to a real code, the `handler_saml.go` handlers.

## Fix 2026-12-03
Not advanced this pass. Plan: (1) `handler_saml.go` tests with the function-field `mockFederationService` (ACS form parsing, RelayState, error mapping to the hosted error page); (2) extend `newACSFixtureWithSigner` to a success path that provisions the user and returns an exchange code, asserting the code is single use; (3) case 15 needs the owner to decide whether the SAML exchange code is bound to the client and redirect URI that started the flow, then pin it.

## Fix 2026-12-04
Cases added:
- Success path (provisioning to a real code) and case 15: `internal/idp/service_saml_acs_success_test.go` `TestHandleSAMLResponse_SuccessIssuesABoundOneTimeCode`: a valid signed Response for a known identity (real `HandleSAMLResponse`, real crewjam SP, real HMAC RelayState) → redirect to the registered redirect URI with `?code=`; the identity's own user is resolved; `ExchangeSAMLCode` with the starting client and the RFC 7636 verifier returns tokens once; a second redemption fails; the RelayState cannot be replayed; a second sign-in's code is refused for another client and that refused attempt burns it. Case 15's client binding is now in the product (`ExchangeSAMLCode` takes `client_id` + PKCE `code_verifier`), so the earlier "owner decision" note is resolved.
- `handler_saml.go`: `internal/idp/handler_saml_test.go` `TestFederationHandler_InitiateSAML` (each required parameter, S256 only, inputs passed unchanged, 302 to the IdP), `TestFederationHandler_SAMLCallback` (no RelayState → 400 with no assertion processing; rejected assertion → 401 with no redirect; success → 302 to the service's redirect), `TestFederationHandler_ExchangeSAMLCode` (bad JSON / missing code, client_id or verifier → 400 with no service call; inputs passed through; refused exchange → 401 with no tokens). The function-field `mockFederationService` gained `initiateSAMLSSOFn`, `handleSAMLResponseFn`, `exchangeSAMLCodeFn` (defaults unchanged).

No bugs found. The RelayState single-use race noted in an earlier pass is fixed on main (`TestEnforceRelayStateSingleUse_Concurrent`).

**Tests:** unit `go test -p 1 ./internal/idp`.

**DB:** none
