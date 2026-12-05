# Single-page app (browser)

A React, Vue, Svelte or plain JS app that signs users in and calls your API with an access token. The overview is in [Integrating an external app](../integration.md). The examples use the host names from its table.

## 1. Register

In the console, under your users' tenant:

1. **Clients → Create**: type `spa`. Token endpoint auth is `none` (public client, PKCE).
2. **Redirect URI**: `https://app.other.example/callback`. **Logout URI** (where logout returns): `https://app.other.example/`.
   CORS follows the redirect URIs, so the app's origin may call the token endpoint. Add a **CORS Origin** only for another origin that has no redirect URI.
3. If the app calls your API, create the API and link this client to it (see [API / resource server](api.md)).

Copy into the app's config:

| Value | Example |
|---|---|
| issuer (`authority`) | `https://identity-api.auth.example.com` (`APP_PUBLIC_HOSTNAME`, not the login host) |
| `client_id` | from the client page |
| `audience` | your API identifier, e.g. `urn:maintainerd:api:3k9x…` or the `https://` URI you chose |
| tenant login host | only for a non-system tenant: `https://acme.identity.auth.example.com` |

## 2. Code ([oidc-client-ts](https://github.com/authts/oidc-client-ts))

```ts
import { UserManager, WebStorageStateStore, InMemoryWebStorage } from 'oidc-client-ts'

const tenantLogin = 'https://acme.identity.auth.example.com' // omit for the system tenant

export const auth = new UserManager({
  authority: 'https://identity-api.auth.example.com',
  client_id: '<client_id>',
  redirect_uri: 'https://app.other.example/callback',
  post_logout_redirect_uri: 'https://app.other.example/',
  scope: 'openid profile email offline_access',
  extraQueryParams: { audience: '<api identifier>' },
  // Keep tokens out of sessionStorage, where any XSS can read them.
  userStore: new WebStorageStateStore({ store: new InMemoryWebStorage() }),
  // A non-system tenant's users log in on their tenant's host. The issuer and
  // every other endpoint stay the same.
  metadataSeed: {
    authorization_endpoint: `${tenantLogin}/oauth/authorize`,
    end_session_endpoint: `${tenantLogin}/oauth/end_session`,
  },
})

// Sign in:            await auth.signinRedirect()
// On /callback:        const user = await auth.signinRedirectCallback()
// Call your API:       fetch(url, { headers: { Authorization: `Bearer ${user.access_token}` } })
// Renew:               await auth.signinSilent()   // uses the refresh token (offline_access)
// Sign out:            await auth.signoutRedirect()
```

The library does the PKCE (`S256`), `state` and `nonce`, and checks the ID token's `iss` against discovery.

Without `metadataSeed`, a non-system tenant's login still works: auth's system login host sends the browser on to the tenant's host. Silent (`prompt=none`) and PAR requests cannot be redirected that way and fail with `invalid_request`, so set it.

## 3. Tokens

- The access token's `aud` is the `audience` you sent and its `permissions` array holds the user's permissions for that API. Without an `audience`, `aud` is your `client_id` and the token only works at userinfo.
- Refresh tokens rotate and are single-use. Renew from one place: two tabs refreshing the same token at once get `invalid_grant`, and a later reuse signs the user out.
- The ID token and `/userinfo` use the OIDC standard claim names (`given_name`, `family_name`, `preferred_username`, `phone_number`, `email_verified`, structured `address`, numeric `updated_at`) and release the same claims for the same scopes.

## Troubleshooting

| Symptom | Cause |
|---|---|
| `issuer mismatch` while loading metadata | `authority` is the login host. Use `APP_PUBLIC_HOSTNAME` |
| Token call blocked by CORS | The page's origin is not the origin of a redirect URI or a CORS Origin of an active client |
| `client_id is not registered for the tenant of this login host` | A silent or PAR request went to another tenant's login host. Set `metadataSeed` |
| `invalid_target` | The client is not linked to that API, or the API is inactive |
| API answers 401 after login | No `audience` was sent, so `aud` is the `client_id` |
| User is signed out after a while with several tabs open | Concurrent refresh reused a rotated refresh token |
