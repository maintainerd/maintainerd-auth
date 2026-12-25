import { createPublicKey, createVerify, createHash } from 'node:crypto'
import { expect, test } from '../../../lib/qa/fixtures'
import { IDENTITY_API, api } from '../../../lib/stack'
import { createClient, decodeJwt, issueTokens, REDIRECT, token, b64url } from './protocol'

// P-OAU-01, P-OAU-02, P-OAU-15…17: discovery and JWKS (inventory §32 rows 1-3).
// Both documents are public; what they advertise must be what the server does.

interface Metadata {
  issuer: string
  authorization_endpoint: string
  token_endpoint: string
  userinfo_endpoint?: string
  jwks_uri: string
  revocation_endpoint: string
  introspection_endpoint: string
  end_session_endpoint?: string
  pushed_authorization_request_endpoint: string
  device_authorization_endpoint: string
  backchannel_authentication_endpoint: string
  response_types_supported: string[]
  response_modes_supported?: string[]
  grant_types_supported: string[]
  subject_types_supported?: string[]
  id_token_signing_alg_values_supported?: string[]
  token_endpoint_auth_methods_supported: string[]
  introspection_endpoint_auth_methods_supported: string[]
  code_challenge_methods_supported: string[]
  request_parameter_supported?: boolean
  request_uri_parameter_supported?: boolean
  scopes_supported: string[]
  acr_values_supported?: string[]
  prompt_values_supported?: string[]
  [key: string]: unknown
}

interface Jwk {
  kty: string
  use?: string
  alg?: string
  kid?: string
  n?: string
  e?: string
  [member: string]: unknown
}

async function getJson<T>(path: string) {
  const ctx = await api(IDENTITY_API)
  try {
    const res = await ctx.get(path)
    return { status: res.status(), headers: res.headers(), body: (await res.json()) as T }
  } finally {
    await ctx.dispose()
  }
}

const OIDC = '/.well-known/openid-configuration'
const AS = '/.well-known/oauth-authorization-server'
const JWKS = '/.well-known/jwks.json'

test.describe.configure({ timeout: 90_000 })

test.describe('discovery', () => {
  test('P-OAU-01 openid-configuration: the OIDC Discovery 1.0 required members, JSON, cacheable', async () => {
    const { status, headers, body } = await getJson<Metadata>(OIDC)
    expect(status).toBe(200)
    expect(headers['content-type']).toContain('application/json')
    // OIDC Discovery §3: issuer, authorization_endpoint, token_endpoint, jwks_uri,
    // response_types_supported, subject_types_supported and
    // id_token_signing_alg_values_supported are REQUIRED.
    for (const member of [
      'issuer',
      'authorization_endpoint',
      'token_endpoint',
      'jwks_uri',
      'response_types_supported',
      'subject_types_supported',
      'id_token_signing_alg_values_supported',
    ]) {
      expect(body, member).toHaveProperty(member)
    }
    expect(body.id_token_signing_alg_values_supported).toContain('RS256') // OIDC Core §15.1: RS256 must be supported
    expect(body.response_types_supported).toEqual(['code'])
    expect(body.code_challenge_methods_supported).toEqual(['S256'])
    expect(body.request_parameter_supported).toBe(false)
    expect(body.request_uri_parameter_supported).toBe(false)
    expect(body.scopes_supported).toContain('openid')
    // The issuer is an https/http URL without query or fragment (RFC 8414 §2).
    const issuer = new URL(body.issuer)
    expect(issuer.search + issuer.hash).toBe('')
    expect(body.issuer.endsWith('/')).toBe(false)
  })

  test('P-OAU-15 the OAuth authorization-server metadata (RFC 8414) agrees with the OIDC document', async () => {
    const [oidc, as] = await Promise.all([getJson<Metadata>(OIDC), getJson<Metadata>(AS)])
    expect(as.status).toBe(200)
    expect(as.body.issuer).toBe(oidc.body.issuer)
    // Every member both documents carry has the same value: one source of truth.
    const disagreements = Object.keys(as.body)
      .filter((k) => k in oidc.body && JSON.stringify(as.body[k]) !== JSON.stringify(oidc.body[k]))
      .map((k) => `${k}: ${JSON.stringify(as.body[k])} vs ${JSON.stringify(oidc.body[k])}`)
    expect(disagreements).toEqual([])
    for (const member of ['issuer', 'token_endpoint', 'response_types_supported']) expect(as.body, member).toHaveProperty(member)
  })

  test('P-OAU-16 every advertised endpoint is served by the stack, with the method it is advertised for', async () => {
    const { body } = await getJson<Metadata>(OIDC)
    const ctx = await api(IDENTITY_API)
    try {
      // The advertised hosts are the deployment's public names; the runner reaches the same server on its port.
      const local = (url: string) => new URL(url).pathname
      const posts = [
        body.token_endpoint,
        body.revocation_endpoint,
        body.introspection_endpoint,
        body.pushed_authorization_request_endpoint,
        body.device_authorization_endpoint,
        body.backchannel_authentication_endpoint,
      ]
      for (const url of posts) {
        const res = await ctx.post(local(url), { form: {} })
        // A protocol answer (400 invalid_request, 401 invalid_client), never 404/405/5xx.
        expect([400, 401], `${url} → ${res.status()}`).toContain(res.status())
        expect(((await res.json()) as { error?: string }).error, url).toBeTruthy()
      }
      const jwks = await ctx.get(local(body.jwks_uri))
      expect(jwks.status()).toBe(200)
      const userinfo = await ctx.get(local(body.userinfo_endpoint!))
      expect(userinfo.status()).toBe(401) // served, and asks for a Bearer token
      expect(userinfo.headers()['www-authenticate']).toMatch(/^Bearer/)
      // The authorization and end-session endpoints are hosted-login pages (UIX), served as HTML.
      for (const url of [body.authorization_endpoint, body.end_session_endpoint!]) {
        const page = await ctx.get(new URL(url).pathname)
        expect(page.status(), url).toBe(200)
        expect(page.headers()['content-type']).toContain('text/html')
      }
    } finally {
      await ctx.dispose()
    }
  })

  test('P-OAU-17 the advertised grant types and client authentication methods are the ones the token endpoint accepts', async ({ operator }) => {
    const { body } = await getJson<Metadata>(OIDC)
    const ctx = await api(IDENTITY_API)
    try {
      const client = await createClient(operator, { grants: ['authorization_code'] })
      for (const grant of body.grant_types_supported) {
        const res = await token(ctx, { grant_type: grant }, { basic: client })
        // Known to the server: refused for what is missing (a code, a token) or for the client, never as an unknown grant.
        expect(res.body.error, `${grant}: ${JSON.stringify(res.body)}`).not.toBe('unsupported_grant_type')
      }
      for (const grant of ['password', 'implicit', 'urn:ietf:params:oauth:grant-type:jwt-bearer']) {
        const res = await token(ctx, { grant_type: grant }, { basic: client })
        expect(res.body.error, grant).toBe('unsupported_grant_type')
        expect(body.grant_types_supported).not.toContain(grant)
      }
      expect(body.token_endpoint_auth_methods_supported).toEqual(
        expect.arrayContaining(['client_secret_basic', 'client_secret_post', 'none', 'private_key_jwt', 'client_secret_jwt']),
      )
      // introspection_endpoint_auth_methods_supported is the same list without `none` (a public client cannot introspect).
      expect(body.introspection_endpoint_auth_methods_supported).toEqual(body.token_endpoint_auth_methods_supported.filter((m) => m !== 'none'))
      expect(body.acr_values_supported).toEqual(['1', '2'])
      expect(body.prompt_values_supported).toEqual(['none', 'login', 'consent', 'select_account'])
    } finally {
      await ctx.dispose()
    }
  })

  test('P-OAU-18 the issuer is the `iss` of the tokens the server mints, and the token endpoint answers on its own host', async ({ operator, readyUser }) => {
    const { body } = await getJson<Metadata>(OIDC)
    const ctx = await api(IDENTITY_API)
    try {
      const client = await createClient(operator)
      const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-iss' }), client)
      expect(decodeJwt(tokens.body.id_token).claims.iss).toBe(body.issuer)
      expect(decodeJwt(tokens.body.access_token).claims.iss).toBe(body.issuer)
      expect(new URL(body.token_endpoint).origin).toBe(new URL(body.issuer).origin)
    } finally {
      await ctx.dispose()
    }
  })
})

test.describe('jwks', () => {
  test('P-OAU-02 JWKS: public RSA signing keys only, each with a kid, no private member', async () => {
    const { status, headers, body } = await getJson<{ keys: Jwk[] }>(JWKS)
    expect(status).toBe(200)
    expect(headers['content-type']).toContain('application/json')
    expect(headers['cache-control']).toMatch(/max-age=\d+/)
    expect(body.keys.length).toBeGreaterThan(0)
    const kids = body.keys.map((k) => k.kid)
    expect(new Set(kids).size, 'kids are unique').toBe(kids.length)
    for (const key of body.keys) {
      expect(key.kty).toBe('RSA')
      expect(key.use).toBe('sig')
      expect(key.kid).toBeTruthy()
      expect(key.n).toBeTruthy()
      expect(key.e).toBe('AQAB')
      // RFC 7518 §6.3.2: the private members of an RSA JWK must never be published.
      for (const secret of ['d', 'p', 'q', 'dp', 'dq', 'qi', 'oth', 'k']) expect(key, `private member ${secret}`).not.toHaveProperty(secret)
      // A 2048-bit modulus at least.
      expect(Buffer.from(key.n!, 'base64url').length).toBeGreaterThanOrEqual(256)
    }
  })

  test('P-OAU-19 the JWKS verifies the signature of the ID token and the access token, and at_hash matches', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    try {
      const client = await createClient(operator)
      const { tokens } = await issueTokens(ctx, await readyUser({ label: 'qa-jwks' }), client)
      const { body: jwks } = await getJson<{ keys: Jwk[] }>(JWKS)
      const meta = (await getJson<Metadata>(OIDC)).body
      for (const jwt of [tokens.body.id_token, tokens.body.access_token] as string[]) {
        const { header } = decodeJwt(jwt)
        expect(meta.id_token_signing_alg_values_supported).toContain(header.alg)
        const jwk = jwks.keys.find((k) => k.kid === header.kid)
        expect(jwk, `kid ${header.kid} is in the JWKS`).toBeDefined()
        const [h, c, s] = jwt.split('.')
        const verify = createVerify('RSA-SHA256').update(`${h}.${c}`)
        expect(verify.verify(createPublicKey({ key: jwk as never, format: 'jwk' }), Buffer.from(s, 'base64url'))).toBe(true)
      }
      const { claims } = decodeJwt(tokens.body.id_token)
      const digest = createHash('sha256').update(tokens.body.access_token).digest()
      expect(claims.at_hash).toBe(b64url(digest.subarray(0, 16)))
      expect(claims.aud).toBe(client.id)
      expect(REDIRECT).toBeTruthy()
    } finally {
      await ctx.dispose()
    }
  })

  test('P-OAU-20 the metadata and JWKS documents answer GET only', async () => {
    const ctx = await api(IDENTITY_API)
    try {
      for (const path of [JWKS, OIDC, AS]) {
        const res = await ctx.post(path, { data: {} })
        expect([404, 405], path).toContain(res.status())
      }
    } finally {
      await ctx.dispose()
    }
  })
})
