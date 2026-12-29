# IDP-059: Our SAML values are there before the identity provider has given its own

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | internal/idp |

## Problem

Most identity providers ask for our entity ID, address and certificate first, and only then show their own values. Our metadata answered with an error until theirs were filled in, so each side waited for the other.

## Change

A SAML provider without any values of its identity provider serves our metadata. One with only some of them is still refused, since that is a mistake to correct.

## Tests

`internal/idp/service_saml_slo_test.go` (`TestSAMLMetadataBeforeTheIdPValues`), `web/e2e/tests/console/identity-providers/new.spec.ts` (C-IDP-64).
