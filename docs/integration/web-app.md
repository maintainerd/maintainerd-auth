# Server-side web app

An app whose server renders pages and keeps the tokens (Express, Next.js server routes, Rails, Django, Spring MVC). The browser only holds the app's own session cookie. The overview is in [Integrating an external app](../integration.md).

## 1. Register

In the console, under your users' tenant:

1. **Clients → Create**: type `traditional`. Token endpoint auth: `client_secret_basic` (or `client_secret_post`, `private_key_jwt`, `client_secret_jwt`).
2. **Redirect URI**: `https://app.other.example/callback`. **Logout URI**: `https://app.other.example/`.
3. Copy the `client_id` and the **secret** (shown once). Store the secret server-side only.
4. If the app calls your API, create the API and link this client to it (see [API / resource server](api.md)).

| Value | Example |
|---|---|
| issuer | `https://identity-api.auth.example.com` (`APP_PUBLIC_HOSTNAME`) |
| `client_id`, `client_secret` | from the client page |
| `audience` | your API identifier |
| tenant login host | only for a non-system tenant: `acme.identity.auth.example.com` |

## 2. Code ([openid-client](https://github.com/panva/openid-client) v6, Node)

```ts
import * as client from 'openid-client'

const config = await client.discovery(
  new URL('https://identity-api.auth.example.com'), '<client_id>', undefined,
  client.ClientSecretBasic('<client_secret>')) // the method registered in step 1

// GET /login
const verifier = client.randomPKCECodeVerifier()
const state = client.randomState()
req.session.oidc = { verifier, state }
res.redirect(client.buildAuthorizationUrl(config, {
  redirect_uri: 'https://app.other.example/callback',
  scope: 'openid profile email offline_access',
  code_challenge: await client.calculatePKCECodeChallenge(verifier),
  code_challenge_method: 'S256',
  state,
  audience: '<api identifier>',
}).href)

// GET /callback
const tokens = await client.authorizationCodeGrant(config, new URL(req.originalUrl, 'https://app.other.example'), {
  pkceCodeVerifier: req.session.oidc.verifier,
  expectedState: req.session.oidc.state,
})
req.session.tokens = tokens // access_token, refresh_token, id_token, expires_in

// Later: await client.refreshTokenGrant(config, req.session.tokens.refresh_token)

// GET /logout
const end = client.buildEndSessionUrl(config, {
  id_token_hint: req.session.tokens.id_token,
  post_logout_redirect_uri: 'https://app.other.example/',
})
// end.host = 'acme.identity.auth.example.com' // a non-system tenant's sessions live on its host
req.session.destroy(() => res.redirect(end.href))
```

PKCE is required while the tenant's `require_pkce` policy is on (the default), even for a confidential client.

For a non-system tenant, the authorize URL from discovery still works: auth's system login host forwards the browser to the tenant's host. Log out on the tenant's host, as above.

## 3. Tokens

- Send `audience` to get a token for your API (`aud` = the identifier, `permissions` = the user's permissions for it).
- Refresh tokens rotate. Store the new one after each refresh and do not refresh the same token from two requests at once (serialize per session).
- The audience survives a refresh; asking for another one gets `invalid_target`.

## Troubleshooting

| Symptom | Cause |
|---|---|
| `issuer mismatch` from discovery | The issuer is the login host. Use `APP_PUBLIC_HOSTNAME` |
| `invalid_client` at the token endpoint | Wrong secret, or the auth method differs from the one registered |
| `invalid_grant` on the code exchange | Code reused or expired, `redirect_uri` differs from the authorize request, or wrong `code_verifier` |
| `invalid_grant` on refresh | The refresh token was already used (rotation), or the login session ended |
| `invalid_target` | The client is not linked to that API |
| Logout does not end the session of a tenant user | The end-session URL used the system login host |
