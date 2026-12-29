# UIX-389: A new application, identity provider and tenant is made step by step

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | High |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

These three have the most settings, and nearly all of them have a right answer already. One long form asked for everything at once, and asked for the settings of a provider before showing the address that the provider wants first.

## Change

- **Application**: type, name and logo, addresses, check. The safe settings for the type are filled in and can be opened in the last step. The last screen has the values to paste, with the secret shown this one time.
- **Identity provider**: provider, keys, who can use it, test. It is saved switched off after the first step, because its redirect address holds an id the server makes. Nobody sees its button until the last step.
- **Tenant**: name, then the first owner: invited by email, someone who has an account, or decided later.
- The edit pages keep every setting on one page.
- A second click on the last button never saves twice, and no message covers it: messages are at the bottom left now, as in Material UI, away from the buttons that save or go on.

Changing a saved provider to one without an issuer, such as GitHub, no longer blocks the save with an error nobody could see.

Reference: Auth0, Okta and Keycloak all ask for the type first and leave the rest for the settings page.

## Tests

`web/console/src/pages/{clients,identity-providers,tenants}/new/*.test.tsx`; `web/e2e/tests/console/clients/create.spec.ts`, `identity-providers/new.spec.ts`, `tenants/create.spec.ts`.
