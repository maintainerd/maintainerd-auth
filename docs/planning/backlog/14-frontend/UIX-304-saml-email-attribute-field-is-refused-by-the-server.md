# UIX-304: The SAML form's Email Attribute field makes the provider impossible to save: the page sends `config.email_attribute`, which the server refuses as an unknown key

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-IDP-27) |
| Mode | Both |
| Component | `web/console/src/components/provider-config/providerConfigSchemas.ts:576` (SAML `email_attribute`), `internal/idp/validation_provider.go:60-70` (`samlConfigAllowedKeys` has `attribute_mapping`, not `email_attribute`) |
| Standard | Every field of a form can be saved |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-b/`, console Identity providers, Registration flows, Invites and Branding lane) |

## Summary
The SAML configuration has an optional Email Attribute ("SAML attribute name that carries the user's email"). Filling it sends `config.email_attribute`; the validator allows only `entity_id`, `sso_url`, `slo_url`, `certificate`, `name_id_format`, `attribute_mapping` and `sign_authn_requests`, so the create is answered 400 "Config unknown configuration key: email_attribute".

## Evidence
- C-IDP-27: a SAML provider with SSO URL, entity id and certificate saves; the same form with Email Attribute `mail` answers 400 and the toast reads `Validation failed: Config unknown configuration key: email_attribute`.

## Impact / failure scenario
An admin who maps the email attribute cannot create or update the SAML provider and has no way to learn that the field is the cause.

## Recommended fix
Send the value as `attribute_mapping: { email: <attribute> }` (the key the federation code reads), or accept `email_attribute` server-side.

## Acceptance criteria
- [x] A SAML provider with an Email Attribute is saved and the mapping reaches the federation code.
- [x] Case C-IDP-27 passes without `knownBug`.

## Tests to add
- Console: provider config build test. Remove the `knownBug('UIX-304', …)` line.

## Resolution
The server reads a SAML `attribute_mapping` as `{ <SAML attribute name>: <target> }` (`extractSAMLClaims`, `validateSAMLAttributeMapping`: the values are the targets), so the console sends `{ "<Email Attribute>": "email" }`, not `{ "email": "<attribute>" }` as the recommended fix above reads (that shape is refused as an unknown target). Entries the form has no field for are kept on save.
