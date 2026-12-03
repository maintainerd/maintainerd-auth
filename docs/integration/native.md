# Native and mobile apps

An iOS, Android or desktop app that signs users in through the system browser (RFC 8252). Never use an embedded web view for login. The overview is in [Integrating an external app](../integration.md).

## 1. Register

In the console, under your users' tenant:

1. **Clients → Create**: type `mobile`. Token endpoint auth is `none` (public client, PKCE).
2. **Redirect URI**, one of:
   - a private-use scheme in reverse-DNS form: `com.example.app:/oauth/callback`
   - a claimed `https` link (Universal Link / App Link): `https://app.example.com/oauth/callback`
   - desktop: a loopback address, `http://127.0.0.1/callback`. Any port matches (RFC 8252 §7.3), so bind an ephemeral one.
3. **Logout URI**, if the app ends the browser session on sign-out.
4. If the app calls your API, link this client to the API (see [API / resource server](api.md)).

| Value | Example |
|---|---|
| issuer | `https://identity-api.auth.example.com` (`APP_PUBLIC_HOSTNAME`) |
| `client_id` | from the client page |
| `audience` | your API identifier |
| tenant login host | only for a non-system tenant: `https://acme.identity.auth.example.com` |

## 2. Code ([AppAuth-iOS](https://github.com/openid/AppAuth-iOS))

```swift
let issuer = URL(string: "https://identity-api.auth.example.com")!

OIDAuthorizationService.discoverConfiguration(forIssuer: issuer) { config, error in
  guard let config = config else { return }
  let request = OIDAuthorizationRequest(
    configuration: config,
    clientId: "<client_id>",
    scopes: [OIDScopeOpenID, OIDScopeProfile, "offline_access"],
    redirectURL: URL(string: "com.example.app:/oauth/callback")!,
    responseType: OIDResponseTypeCode,
    additionalParameters: ["audience": "<api identifier>"])
  self.flow = OIDAuthState.authState(byPresenting: request, presenting: self) { state, error in
    // state?.lastTokenResponse?.accessToken; keep `state` in the Keychain
  }
}
// Fresh token for each call: state.performAction { accessToken, idToken, error in … }
```

AppAuth adds PKCE (`S256`), `state` and `nonce`. AppAuth-Android is the same shape: `AuthorizationServiceConfiguration.fetchFromIssuer`, `AuthorizationRequest.Builder(…).setAdditionalParameters(mapOf("audience" to …))`.

For a non-system tenant, build the configuration by hand with the tenant's login host as the authorization endpoint and discovery's token endpoint, or rely on auth forwarding the browser from the system login host to the tenant's.

## 3. Tokens

- Store the refresh token in the Keychain / Keystore, never in plain preferences.
- Refresh tokens rotate. `performAction` serializes refreshes; if you refresh by hand, never run two at once.
- The access token's `aud` is the `audience` you sent; `permissions` holds the user's permissions for that API.

## Troubleshooting

| Symptom | Cause |
|---|---|
| Discovery fails or the issuer does not match | The issuer is the login host. Use `APP_PUBLIC_HOSTNAME` |
| `redirect_uri` refused | Not registered exactly. Only loopback redirects ignore the port |
| Login never returns to the app | The custom scheme or claimed link is not registered with the OS |
| `invalid_grant` on refresh | The refresh token was already used, or the login session ended |
| `invalid_target` | The client is not linked to that API |
