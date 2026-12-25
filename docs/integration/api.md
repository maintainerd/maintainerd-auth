# API / resource server

An HTTP API that accepts maintainerd-auth access tokens. The overview is in [Integrating an external app](../integration.md); its §5 is the full list of checks.

## 1. Register

In the console, under the tenant that owns the API:

1. **Services → Create**, then **APIs → Create** under it. Set the **identifier** to an absolute `https://` URI you own (e.g. `https://orders.example.com`), or leave it empty for a generated `urn:maintainerd:api:…`. Identifiers are unique across all tenants and are the token `aud`.
2. Add the API's **permissions** (e.g. `orders:read`, `orders:write`), and grant them to users through **roles**, or to m2m clients directly.
3. On every client that calls this API: **Client → APIs → link** this API. A client can only get tokens for APIs it is linked to. A client that asks for consent (the default) must also request the permissions as scopes ([integration §4](../integration.md#4-tokens-for-your-api-audience)).
4. Note the tenant's **UUID**: the `tenant_id` claim of any token the tenant issues. Every tenant's tokens share one issuer and one key set, so the tenant check is what keeps another tenant's tokens out.

| Value | Example |
|---|---|
| issuer | `https://identity-api.auth.example.com` |
| JWKS | `jwks_uri` from discovery (`https://identity-api.auth.example.com/.well-known/jwks.json`) |
| audience | the API identifier |
| tenant | the tenant UUID |

## 2. Code

### Node ([jose](https://github.com/panva/jose))

```ts
import { createRemoteJWKSet, jwtVerify } from 'jose'

const issuer = 'https://identity-api.auth.example.com'
const jwks = createRemoteJWKSet(new URL(`${issuer}/.well-known/jwks.json`))

export async function authenticate(authorization: string | undefined) {
  const token = authorization?.match(/^Bearer (.+)$/)?.[1]
  if (!token) throw new Error('missing bearer token')
  const { payload } = await jwtVerify(token, jwks, {
    issuer,
    audience: '<api identifier>',
    typ: 'at+jwt',                 // refuses ID and refresh tokens
    algorithms: ['RS256', 'PS256'],
    clockTolerance: 30,
  })
  if (payload.tenant_id !== '<tenant uuid>') throw new Error('wrong tenant')
  if (payload.cnf) throw new Error('DPoP-bound token sent as Bearer')
  return payload // authorize on (payload.permissions as string[])
}
```

`@maintainerd/maintainerd-sdk-javascript`'s `TokenVerifier` does the same with `expectedTenant`.

### Go ([maintainerd-sdk](https://github.com/maintainerd/maintainerd-sdk))

```go
v, err := auth.NewVerifier(ctx, issuer+"/.well-known/jwks.json", issuer, "<api identifier>")
if err != nil { return err }
v.ExpectedTenant = "<tenant uuid>"

mux.Handle("/orders", v.Middleware(auth.RequirePermission("orders:read", ordersHandler)))
```

The middleware checks the signature, `typ: at+jwt`, issuer, audience, tenant, `exp`/`nbf` with 30 s leeway, the `token_type` claim and DPoP proofs, and answers RFC 6750 `WWW-Authenticate` errors.

## 3. Authorize

- Authorize on the `permissions` array. `scope` is not a permission list: a client's allowed scopes are free-form strings and grant nothing.
- `sub` is the user, or for an m2m token the client's service name or `client_id`. `client_id` is the calling app.
- A JWT stays valid until it expires. For a check that sees revocation, call the introspection endpoint with an `m2m` client of the same tenant ([integration §6](../integration.md#6-introspection-and-revocation)).
- A token with `cnf.jkt` is DPoP-bound: require `Authorization: DPoP <token>` with a valid proof ([integration §7](../integration.md#7-dpop-optional)).

## Troubleshooting

| Symptom | Cause |
|---|---|
| `aud` mismatch | The caller sent no `audience`, so `aud` is its `client_id`; or it is not linked to this API |
| `iss` mismatch | The verifier was configured with the login host instead of `APP_PUBLIC_HOSTNAME` |
| `typ` refused | An ID token or refresh token was sent as the bearer |
| Token valid but no `permissions` | The user's roles grant no permission of this API; the client asks for consent and did not request the permissions as scopes; or the token was minted for another audience |
| Unknown `kid` right after a key rotation | The JWKS cache is stale. jose and both SDKs refetch on an unknown `kid` |
