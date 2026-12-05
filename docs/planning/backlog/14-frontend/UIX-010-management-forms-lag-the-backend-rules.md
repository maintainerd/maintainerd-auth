# UIX-010: Management forms lag the backend: IPv4-only IP rules, no API identifier, no SAML request signing, no statement `sid`, "log" SMS provider in production

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Parity |
| Severity | Medium |
| Confidence | Confirmed |
| Mode | Console |
| Component | `web/console/src/pages/security/ip-restrictions/components/IpRuleDialog.tsx`, `pages/apis/form/ApiAddOrUpdateForm.tsx`, `lib/validations/{apiSchema,clientSchema,policySchema}.ts`, `components/provider-config/providerConfigSchemas.ts`, `pages/messaging/sms/{SMSConfigPage,SMSDeliveryPage}.tsx`, `pages/workload-identity/form/*` |
| Standard | Client validation mirrors server validation (no stricter, no looser) |
| Found | Frontend audit 2026-12-03 |

## Summary
Fields and rules the backend gained, which the console blocks or cannot express:

| # | Backend | Console today |
|---|---|---|
| 1 | IP rules accept IPv6 and CIDR (`21ef3ca9`, TEN-021) | IPv4-only regex rejects IPv6 before submit (`IpRuleDialog.tsx:25-31`) |
| 2 | API `identifier` may be an absolute `https://` URI or a URN; unique across tenants (`f65be704`, `24cea729`, ECO-017) | No identifier field; every API gets a generated URN (`apiSchema.ts`, `ApiAddOrUpdateForm.tsx`; request type already has `identifier?`, `services/api/api/types.ts:44`) |
| 3 | SAML `sign_authn_requests` (IDP-018, `064ed2f6`) | No toggle; the fix note says "set it through the API" |
| 4 | Policy statements take `sid` (`internal/iam/validation_policy.go:28-61`) | Schema has no `sid`; it cannot be seen or edited (`policySchema.ts:11-26`) |
| 5 | SMS `log` provider is development-only; messagebird removed (`99a5b2ac`) | "Log (testing)" offered everywhere (`SMSConfigPage.tsx:40`); `messagebird` label kept (`SMSDeliveryPage.tsx:18`) |
| 6 | Wildcard refused in `allowed_scopes` (`293c4dff`) | No client rule (`clientSchema.ts:245` checks presence only) |
| 7 | WIF mints only for an API linked to its client (`2f6deb00`) | Form picks a client only; the rule appears as a server error (`workloadIdentitySchema.ts:178`) |

## Impact
Operators cannot add IPv6 allow-lists, cannot give an API a stable public audience (RFC 8707 resources need it), cannot enable signed AuthnRequests for IdPs that require them, and see a production-invalid SMS option.

## Recommended fix
1. IP rule: accept IPv4/IPv6 with optional prefix (`/0-32`, `/0-128`); one shared validator mirrored from the backend rule.
2. API form: optional "Identifier (audience)" on create, `https://` or `urn:` only, immutable after create (show read-only on edit); map the 409 "identifier already in use".
3. SAML: "Sign authentication requests" switch in the SAML provider config, with a note that the IdP must import the current SP metadata (rotation changes the key).
4. Policy editor: optional `Sid` per statement (`^[A-Za-z0-9_.-]{0,128}$`); show it in policy details.
5. SMS: show `log` only when the backend says it is allowed (expose allowed providers from the SMS config GET or setup status); drop `messagebird`.
6. Client form: refuse `*` in allowed scopes with the server's wording.
7. WIF form: show the client's linked APIs and require the audience to be one of them.

Preserves: existing schemas and server error mapping; the server stays authoritative.

## Acceptance criteria
- [ ] `2001:db8::/32` saves as an IP rule.
- [ ] An API can be created with `https://api.example.com/billing` as identifier.
- [ ] The SAML switch round-trips `sign_authn_requests`.
- [ ] A policy saved with `sid` keeps it after edit.
- [ ] In production the SMS form offers no `log` provider.

## Tests to add
- `IpRuleDialog.test.tsx` (IPv6, CIDR, invalid), `apiSchema.test.ts` (identifier forms), `policySchema.test.ts` (sid), `providerConfigSchemas.test.ts` (sign flag), `SMSConfigPage.test.tsx` (provider list from the backend).

## Related
TEN-021, ECO-017, IDP-018, IAM-008, PLT-006, UIX-016.

## Fix 2026-12-04
1. IP rules: `lib/ip.ts` `isIpOrCidr` mirrors `ipOrCIDR` (`net.ParseIP`/`ParseCIDR`): IPv4/IPv6, prefix /0-32 or /0-128. `IpRuleDialog` uses it. Test `lib/ip.test.ts` (`2001:db8::/32` passes).
2. API identifier: optional "Identifier (audience)" on create (`https://` URI or `urn:`, no fragment, ≤255; `isApiIdentifier` mirrors `validateAPIIdentifier`), read-only on edit, server field errors mapped. Test `lib/validations/apiSchema.test.ts`.
3. SAML: "Sign authentication requests" switch (`sign_authn_requests`) in the SAML provider schema; the existing switch serializer round-trips it. Test in `useProviderConfig.test.ts`.
4. Policy `sid`: optional per statement (`^[A-Za-z0-9_.-]*$`, ≤128), sent only when set, shown on the statements tab. Test `policySchema.test.ts`.
5. SMS: backend `SMSConfigResponseDTO.allowed_providers` (from the same `smsProviders()` the validator uses; `log` only when `APP_ENV=development`); the console offers exactly those (production providers when unknown, plus the saved one), and `messagebird` is gone. Tests: Go `TestSMSConfigUpdateRequestDTO_Validate/allowed providers follow the environment`, vitest `smsProviders.test.ts`. No route change.
6. Wildcard scope: `validateClientOAuthConfig` refuses `*`, `*:*` with the server's wording (mirrors `client_matrix.go`). Test in `clientSchema.test.ts`.
7. WIF: the form lists the selected client's active linked API identifiers as one-click audiences and refuses any other audience before submit (mirrors `verifyIssuedAudience`). Test in `WorkloadIdentityAddOrUpdateForm.test.tsx`.
