# IDP-018: SAML SP has no key pair — AuthnRequests and SLO messages are unsigned, encrypted assertions are impossible, only one IdP certificate can be trusted (no rollover), and assertions without `AudienceRestriction` are accepted

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code and in crewjam/saml v0.5.1 source) |
| Mode | Both |
| Component | `internal/idp/saml_provider.go` (`buildSAMLServiceProvider`, `buildIDPEntityDescriptor`), `internal/idp/types.go` (`SAMLProviderConfig`), `internal/idp/service_saml_slo.go` |
| Standard | SAML 2.0 Profiles §4.4.4.1 (LogoutRequest MUST be signed or otherwise integrity-protected) and §4.1.4.2 (bearer assertions MUST contain an AudienceRestriction for the SP); SAML 2.0 Metadata §2.4.4 (`AuthnRequestsSigned`, `KeyDescriptor`); OWASP SAML Security Cheat Sheet |

## Summary
`buildSAMLServiceProvider` never sets `Key`, `Certificate` or `SignatureMethod` on the crewjam `ServiceProvider`. Consequently: (1) AuthnRequests, LogoutRequests and LogoutResponses are sent unsigned — IdPs configured with "require signed requests" (common for ADFS, Shibboleth, Okta/Entra hardened apps) reject them, and the SP-initiated LogoutRequest violates the SAML logout profile; (2) the SP metadata advertises no `KeyDescriptor`, so IdPs cannot encrypt assertions and user PII travels in clear through the browser; (3) `SAMLProviderConfig` holds a single `certificate`, so an IdP certificate rollover requires a hard cut-over (logins fail between the IdP switching and the admin updating maintainerd); (4) crewjam treats an assertion with **no** `AudienceRestriction` as valid and the code does not override `ValidateAudienceRestriction`.

## Evidence
`internal/idp/saml_provider.go:235-245`
```go
sp := &crewsaml.ServiceProvider{
	EntityID:              spEntityID,
	MetadataURL:           *parsedMeta,
	AcsURL:                *parsedACS,
	SloURL:                parsedSLO,
	LogoutBindings:        logoutBindings,
	IDPMetadata:           idpMeta,
	AuthnNameIDFormat:     nameIDFmt,
	AllowIDPInitiated:     false,
	MetadataValidDuration: 24 * time.Hour,
}
```
crewjam v0.5.1 `service_provider.go:550, 1384, 1498` — requests/logout messages are signed only `if sp.SignatureMethod != ""`; `:191-192` — metadata `KeyDescriptor`s only `if sp.Certificate != nil`; `:1247` — `audienceRestrictionsValid := len(assertion.Conditions.AudienceRestrictions) == 0`.
`internal/idp/types.go:113-114` — `Certificate string` (single PEM); `buildIDPEntityDescriptor` (`saml_provider.go:154-175`) builds one signing `KeyDescriptor`.
`internal/idp/service_saml_slo.go:91-101` — `sp.MakeLogoutRequest(...)` + `logoutReq.Redirect(relayState)` → unsigned redirect-binding LogoutRequest.

Done well (for contrast): inbound SLO messages *require* a signature with SHA-1 refused (`saml_slo.go:45-56, 109-175`), IdP-initiated SSO is disabled, `InResponseTo` is bound via signed single-use RelayState, and inflate is size-capped.

## Impact / failure scenario
- Interop failures with enterprise IdPs that require signed AuthnRequests / LogoutRequests (enterprise SSO cannot be onboarded).
- No assertion encryption option for customers whose policy requires it.
- Certificate rollover causes a login outage window per IdP.
- An IdP that issues assertions without audience restriction (misconfiguration) could have an assertion meant for another SP accepted, if it also satisfies `InResponseTo`/`Recipient` (low likelihood given the `InResponseTo` binding, hence defense in depth).

## Root cause
The SP was built without a credential model (per-tenant or per-provider SP key) or multi-certificate trust.

## Recommended fix
1. Generate an SP signing/encryption key pair per IdP (or per tenant), store the private key encrypted at rest (reuse the signing-key KEK machinery), set `Key`, `Certificate`, `SignatureMethod = RSA-SHA256`; publish it in metadata; sign AuthnRequests (opt-in per IdP) and always sign LogoutRequest/LogoutResponse.
2. Accept `EncryptedAssertion` (crewjam decrypts with `sp.Key`) and offer `WantAssertionsEncrypted`.
3. Allow multiple IdP certificates (`certificates: []`) and/or periodic import from the IdP metadata URL (with the SSRF-safe client), surfacing `certificate_expires_at` warnings.
4. Set `sp.ValidateAudienceRestriction` to require at least one `AudienceRestriction` containing our entity ID.

## Acceptance criteria
- [ ] SP metadata contains signing and encryption `KeyDescriptor`s.
- [ ] Outbound LogoutRequest/LogoutResponse are signed; AuthnRequest signing is configurable.
- [ ] Encrypted assertions are accepted.
- [ ] Two IdP certificates can be trusted simultaneously.
- [ ] An assertion without `AudienceRestriction` is rejected.

## Tests to add
- `saml_provider` tests: metadata includes KeyDescriptors; signed LogoutRequest verifies with SP cert.
- `service_saml_test.go`: encrypted assertion accepted; assertion without AudienceRestriction rejected; assertion signed by second configured cert accepted.

## Related
- TST-003 (area 11) — SAML ACS assertion-validation tests.
- IDP-017 (SAML not brokered), IDP-027 (non-atomic single-use guards).
- Area 07 (platform) — key custody/KEK reuse.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (recommendation 4, branch `worktree-agent-a0cc963cf0d85887d`, commit `e5fedadc`).** `buildSAMLServiceProvider` sets `ValidateAudienceRestriction`: an assertion must carry an `AudienceRestriction` naming this SP's entity ID; none (crewjam's default accepted that) or another SP's is refused.
**Test** (fails without the fix): `TestBuildSAMLServiceProvider_RequiresAudienceRestriction`.
**Left open.** Recommendations 1-3: a per-IdP SP key pair (KEK-encrypted), signed AuthnRequest/LogoutRequest/LogoutResponse, `KeyDescriptor`s in metadata, `EncryptedAssertion`, and more than one trusted IdP certificate (the SLO verifier `readSAMLLogoutMessage` takes a single `*x509.Certificate` too).

## Fix 2026-11-28 (sweep 4)
- Not changed: a per-IdP SP key pair (KEK-encrypted), signed AuthnRequest/Logout messages, `KeyDescriptor`s, `EncryptedAssertion` and more than one trusted certificate need a schema change and SAML library work.

## Fix 2026-12-03
- **SP key pair from the signing-key model (rec. 1):** `buildSAMLServiceProvider` sets `sp.Key` to the deployment's active token-signing key (new `jwt.ActiveSigningKey()`, fed by the `signing_keys` table through the existing sync), with a certificate for it (`samlSPKeyPair`). The certificate is deterministic per kid (serial from the kid, fixed validity, cached), so SP metadata is stable until the key rotates. Rotation goes through the existing signing-key Rotate/Retire lifecycle, as Keycloak's realm key does for SAML. No new key store, no new secret at rest.
- SP metadata (`/federation/saml/metadata/{id}`) now publishes the key: an encryption `KeyDescriptor` always, plus a signing one when the provider opts in.
- **Signed requests:** new SAML config key `sign_authn_requests` (allow-listed in `samlConfigAllowedKeys`; off by default, so existing IdPs see no change). When on, AuthnRequests are signed (HTTP-Redirect binding: `SigAlg` + `Signature`, RSA-SHA256), so are LogoutRequests, and metadata sets `AuthnRequestsSigned="true"`.
- **Encrypted assertions (rec. 2):** with `sp.Key` set, crewjam decrypts `EncryptedAssertion` with it. An IdP that imports our metadata can encrypt.
- Rec. 4 (AudienceRestriction) was done earlier.
- Limits: only the active key is published and decrypts. After a rotation the IdP must re-import SP metadata; marked with a `shortcut:` comment, and the upgrade is to also publish the retiring keys. The console has no toggle for `sign_authn_requests`; set it in the provider config JSON through the API.
- Left open (rec. 3): trusting more than one IdP certificate (`certificates: []` for IdP-side rollover; the SLO verifier `readSAMLLogoutMessage` takes one certificate).
- Tests: `TestBuildSAMLServiceProvider_SPKeyPair` (certificate for the signing key, published, stable; opted-in redirect AuthnRequest signature verifies against the SP key; rotation changes the SP key). Existing ACS/SLO suites pass with the key loaded.

## Fix 2026-12-03
- **More than one trusted IdP certificate (rec. 3):** the provider's `config.certificate` may hold several concatenated PEM certificates (a PEM bundle, as Keycloak's "validating X509 certificates" list; no new config key, no console change). `parsePEMCertificates` replaces `parsePEMCertificate`. The ACS (`buildIDPEntityDescriptor` publishes them all; `sp.SignatureVerifier = samlCertsVerifier`) and the SLO verifier (`readSAMLLogoutMessage` and the redirect/POST verifiers now take `[]*x509.Certificate`) accept a signature by any of them. Each certificate is tried with a store of its own: goxmldsig refuses a signature without KeyInfo when its store has two roots. An empty list fails closed. `certificate_expires_at` is the latest expiry of the bundle.
- **Current + next SP key:** the signing-key sync (`oauth.syncSigningKeys`) now also records every active row whose private key this process holds (`jwt.InstallPrivateKeyRing` / `PrivateKeyRing`, newest first, with `created_at`). `samlSPKeys` picks the current SP key: the newest key published for at least `samlSPKeyRollover` (24 h, the SP metadata's `validUntil`), else the oldest. Newer keys are "next": `samlSPMetadata` publishes them beside the current one (encryption, plus signing when `sign_authn_requests`). The SP signs with the current key. `parseSAMLResponse` retries decryption with every other held key, so an assertion encrypted to the next key, or to the previous one until the IdP refreshes metadata, still decrypts. JWT signing is unchanged (the newest key still signs tokens at once). The `shortcut:` comment is gone.
- Preserved: a single-certificate provider behaves as before; with one signing key the SP metadata is unchanged; an untrusted signer is still refused.
- Tests (fail without the fix): `TestSAML_IdPCertificateRollover` (ACS with either certificate, with and without KeyInfo; untrusted signer refused; SLO both bindings; expiry), `TestSAML_SPKeyRollover` (overlap: old key signs, both published; assertion encrypted to the next key decrypts; after the window the new key signs alone). `TestSigningKeySet_SharedAcrossReplicasAndRestarts` checks the ring. Failure shown by overlay (no verifier: the without-KeyInfo cases fail; no rollover/no retry: the overlap and decrypt cases fail).
- Docs: `docs/features/federation.md`.
- DB: none.
- Not done: the console has no UI hint that `certificate` accepts a bundle (the field already takes free text).
