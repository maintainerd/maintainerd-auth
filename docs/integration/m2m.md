# Machine-to-machine (service or job)

A backend service, cron job or CLI that calls an API as itself, with no user. The overview is in [Integrating an external app](../integration.md).

## 1. Register

In the console, under the tenant that owns the API:

1. **Clients → Create**: type `m2m`. Token endpoint auth: a secret (`client_secret_basic` / `client_secret_post`), or `private_key_jwt` with the client's public JWKS registered. Never `none`.
2. **Link the client to the API** (Client → APIs).
3. Grant the client the API's permissions it needs, directly or through a role.
4. Copy the `client_id` and the secret (shown once), or keep the private key in your secret store.

## 2. Code

### HTTP

```sh
curl -s https://identity-api.auth.example.com/api/v1/oauth/token \
  -u "$CLIENT_ID:$CLIENT_SECRET" \
  -d grant_type=client_credentials \
  -d audience=urn:maintainerd:api:3k9x…
```

The answer has `access_token`, `token_type`, `expires_in`. Cache the token until shortly before `expires_in` runs out; do not mint one per request.

### Go ([maintainerd-sdk](https://github.com/maintainerd/maintainerd-sdk))

```go
p, err := auth.Discover(ctx, "https://identity-api.auth.example.com", nil)
if err != nil { return err }
creds, err := sdk.ClientCredentials(sdk.ClientCredentialsConfig{
    TokenEndpoint: p.TokenEndpoint, ClientID: id, ClientSecret: secret,
    Audience: "urn:maintainerd:api:3k9x…",
})
token, err := creds.Token(ctx) // cached; replaced 30 s before expiry
```

`sdk.PrivateKeyJWT` takes `PrivateKeyPEM` (and optionally `KeyID`) instead of a secret.

### Node (`@maintainerd/maintainerd-sdk-javascript`)

```ts
import { discover, clientCredentials } from '@maintainerd/maintainerd-sdk-javascript'

const p = await discover('https://identity-api.auth.example.com')
const creds = clientCredentials({ tokenEndpoint: p.token_endpoint, clientId, clientSecret, audience: 'urn:maintainerd:api:3k9x…' })
const token = await creds.token()
```

`privateKeyJwt` takes a PKCS#8 PEM instead of a secret.

## 3. Tokens

- `aud` is the API identifier, `sub` the client's service name or `client_id`, `client_id` the client, `tenant_id` its tenant. A service-bound client's token also has `svc`.
- Authorization is in `permissions`, from the client's roles and direct permissions. The `scope` request parameter grants nothing and the token's `scope` is empty.
- No refresh token is issued. Mint a new token when the old one expires.

## Troubleshooting

| Symptom | Cause |
|---|---|
| `invalid_client` | Wrong secret; the method differs from the registered one; for `private_key_jwt`, the assertion's `iss`/`sub` is not the `client_id`, its `aud` is not the token endpoint, or its key is not in the client's JWKS |
| `invalid_target` | The client is not linked to that API, or the API is inactive |
| `unauthorized_client` | The client does not have the `client_credentials` grant enabled |
| API answers 401 | No `audience` was sent, so `aud` is the `client_id` |
| API answers 403 | The client has no permission of that API |
