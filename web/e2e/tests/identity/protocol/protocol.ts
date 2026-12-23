import { createHash, randomBytes } from 'node:crypto'
import { expect, type APIRequestContext, type APIResponse } from '@playwright/test'
import type { CreatedUser } from '../../../lib/qa/fixtures'
import type { Operator } from '../../../lib/qa/operator'
import { RP } from '../../../lib/seed'
import { randomInt } from 'node:crypto'
import { api, clientIp, IDENTITY_API } from '../../../lib/stack'

// Helpers of the protocol lane (docs/qa/README.md P-OAU): contract tests talk
// to the token endpoints from the runner, the way a relying party's backend
// does. A user "signs in" through the API (the hosted login's own call) and the
// bearer token it returns is what /oauth/authorize reads as the session.

/**
 * A header that gives one request its own client IP. The login and token routes
 * budget failures per IP (10 a minute on the token endpoint), and a protocol
 * test makes many refused calls on purpose: each is a different caller.
 */
export const ip = (): Record<string, string> => ({ 'X-Forwarded-For': clientIp(randomInt(1, 0xffffff)) })

export const b64url = (b: Buffer | string) => Buffer.from(b).toString('base64url')
export const REDIRECT = `${RP}/cb`

export interface Pkce {
  verifier: string
  challenge: string
}

export function pkce(): Pkce {
  const verifier = b64url(randomBytes(48))
  return { verifier, challenge: b64url(createHash('sha256').update(verifier).digest()) }
}

export interface TestClient {
  /** The public OAuth client_id (the "identifier"). */
  id: string
  /** The management API uuid. */
  uuid: string
  secret?: string
}

export interface ClientOptions {
  type?: 'spa' | 'traditional' | 'm2m' | 'mobile'
  authMethod?: string
  grants?: string[]
  scopes?: string[]
  requireConsent?: boolean
  redirectUris?: string[]
  logoutUris?: string[]
  extraConfig?: Record<string, unknown>
  /** Fields next to `config`: backchannel_logout_uri, … */
  extra?: Record<string, unknown>
}

/** Registers a client of its own through the management API (the operator is acr=2). */
export async function createClient(operator: Operator, opts: ClientOptions = {}): Promise<TestClient> {
  const type = opts.type ?? 'traditional'
  const providers = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', '/api/v1/identity_providers?page=1&limit=10')
  const name = `qa-p-${randomBytes(4).toString('hex')}`
  const created = await operator.api<{
    client: { client_id: string; identifier: string }
    credentials?: { client_secret?: string }
  }>('POST', '/api/v1/clients', {
    name,
    display_name: `QA ${name}`,
    client_type: type,
    domain: new URL(RP).hostname,
    status: 'active',
    identity_provider_id: providers.rows[0].identity_provider_id,
    ...opts.extra,
    config: {
      grant_types: opts.grants ?? ['authorization_code', 'refresh_token'],
      token_endpoint_auth_method: opts.authMethod ?? (type === 'spa' || type === 'mobile' ? 'none' : 'client_secret_basic'),
      allowed_scopes: opts.scopes ?? ['openid', 'profile', 'email', 'offline_access'],
      require_consent: opts.requireConsent ?? false,
      ...opts.extraConfig,
    },
  })
  const uris = type === 'm2m' ? [] : (opts.redirectUris ?? [REDIRECT])
  for (const uri of uris) {
    await operator.api('POST', `/api/v1/clients/${created.client.client_id}/uris`, { uri, type: 'redirect_uri' })
  }
  for (const uri of opts.logoutUris ?? []) {
    await operator.api('POST', `/api/v1/clients/${created.client.client_id}/uris`, { uri, type: 'logout_uri' })
  }
  return { id: created.client.identifier, uuid: created.client.client_id, secret: created.credentials?.client_secret }
}

/** The hosted login's own call: a bearer token that is the user's session for `clientId`. */
export async function signIn(ctx: APIRequestContext, user: CreatedUser, clientId: string, extraHeaders: Record<string, string> = {}): Promise<string> {
  const res = await ctx.post(`/api/v1/login?client_id=${encodeURIComponent(clientId)}`, {
    data: { username: user.username, password: user.password },
    headers: { ...ip(), ...extraHeaders },
  })
  const body = (await res.json()) as { data?: { access_token?: string } }
  expect(res.status(), JSON.stringify(body)).toBe(200)
  return body.data!.access_token!
}

export interface Authorization {
  code: string
  verifier: string
  state: string
  nonce: string
}

/** GET /oauth/authorize as the signed-in user; returns the code carried by the redirect it answers. */
export async function authorize(
  ctx: APIRequestContext,
  bearer: string,
  clientId: string,
  over: Record<string, string | undefined> = {},
): Promise<Authorization> {
  const { verifier, challenge } = pkce()
  const state = b64url(randomBytes(12))
  const nonce = b64url(randomBytes(12))
  const res = await authorizeRaw(ctx, bearer, { client_id: clientId, state, nonce, code_challenge: challenge, ...over })
  const body = (await res.json()) as { data?: { redirect_uri?: string } }
  expect(res.status(), JSON.stringify(body)).toBe(200)
  const params = new URL(body.data!.redirect_uri!).searchParams
  expect(params.get('error'), JSON.stringify(body)).toBeNull()
  expect(params.get('state')).toBe(over.state === undefined ? state : over.state)
  return { code: params.get('code')!, verifier: over.__verifier ?? verifier, state, nonce }
}

export function authorizeRaw(ctx: APIRequestContext, bearer: string | undefined, params: Record<string, string | undefined>): Promise<APIResponse> {
  const q = new URLSearchParams()
  const all: Record<string, string | undefined> = {
    response_type: 'code',
    redirect_uri: REDIRECT,
    scope: 'openid profile email',
    code_challenge_method: 'S256',
    ...params,
  }
  for (const [k, v] of Object.entries(all)) if (v !== undefined && !k.startsWith('__')) q.set(k, v)
  return ctx.get(`/api/v1/oauth/authorize?${q}`, { maxRedirects: 0, headers: { ...ip(), ...(bearer ? { Authorization: `Bearer ${bearer}` } : {}) } })
}

export interface TokenResult {
  status: number
  body: Record<string, any> // eslint-disable-line @typescript-eslint/no-explicit-any
  headers: Record<string, string>
}

function defined(form: Form): Record<string, string> {
  return Object.fromEntries(Object.entries(form).filter((e): e is [string, string] => e[1] !== undefined))
}

async function read(res: APIResponse): Promise<TokenResult> {
  const text = await res.text()
  let body: Record<string, unknown> = {}
  try {
    body = JSON.parse(text)
  } catch {
    body = { raw: text }
  }
  return { status: res.status(), body, headers: res.headers() }
}

/** Form fields; an undefined one is simply not sent. */
export type Form = Record<string, string | undefined>

export type ClientAuth = { basic: TestClient } | { post: TestClient } | { none: string } | undefined

/** POST /oauth/token, form-encoded, authenticating as RFC 6749 §2.3 describes. */
export async function token(ctx: APIRequestContext, form: Form, auth?: ClientAuth): Promise<TokenResult> {
  const body = defined(form)
  const headers: Record<string, string> = { ...ip() }
  if (auth && 'basic' in auth) {
    headers.Authorization = `Basic ${Buffer.from(`${encodeURIComponent(auth.basic.id)}:${encodeURIComponent(auth.basic.secret!)}`).toString('base64')}`
  } else if (auth && 'post' in auth) {
    body.client_id = auth.post.id
    body.client_secret = auth.post.secret!
  } else if (auth && 'none' in auth) {
    body.client_id = auth.none
  }
  return read(await ctx.post('/api/v1/oauth/token', { form: body, headers }))
}

export async function post(ctx: APIRequestContext, path: string, form: Form, auth?: ClientAuth, headers: Record<string, string> = {}): Promise<TokenResult> {
  const body = defined(form)
  const h = { ...ip(), ...headers }
  if (auth && 'basic' in auth) h.Authorization = `Basic ${Buffer.from(`${auth.basic.id}:${auth.basic.secret}`).toString('base64')}`
  else if (auth && 'post' in auth) Object.assign(body, { client_id: auth.post.id, client_secret: auth.post.secret })
  else if (auth && 'none' in auth) body.client_id = auth.none
  return read(await ctx.post(path, { form: body, headers: h }))
}

export function decodeJwt(jwt: string): { header: Record<string, any>; claims: Record<string, any> } { // eslint-disable-line @typescript-eslint/no-explicit-any
  const [h, c] = jwt.split('.')
  return { header: JSON.parse(Buffer.from(h, 'base64url').toString()), claims: JSON.parse(Buffer.from(c, 'base64url').toString()) }
}

/** The shape of every OAuth error answer: `error`, `error_description`, no envelope. */
export function expectOAuthError(res: TokenResult, status: number, error: string): void {
  expect(res.status, JSON.stringify(res.body)).toBe(status)
  expect(res.body.error, JSON.stringify(res.body)).toBe(error)
  expect(typeof res.body.error_description).toBe('string')
  expect(res.body, 'a protocol error is not the generic envelope').not.toHaveProperty('success')
}

export function expectNoStore(res: TokenResult): void {
  expect(res.headers['cache-control']).toContain('no-store')
  expect(res.headers.pragma).toBe('no-cache')
}

/** A user who has signed in before plus a context from its own IP, ready for the code flow. */
export async function apiContext(): Promise<APIRequestContext> {
  return api(IDENTITY_API)
}

/** A confidential client plus a user's code, exchanged: the usual starting point of a token test. */
export async function issueTokens(
  ctx: APIRequestContext,
  user: CreatedUser,
  client: TestClient,
  scope = 'openid profile email offline_access',
): Promise<{ tokens: TokenResult; bearer: string; auth: Authorization }> {
  const bearer = await signIn(ctx, user, client.id)
  const auth = await authorize(ctx, bearer, client.id, { scope })
  const tokens = await token(
    ctx,
    { grant_type: 'authorization_code', code: auth.code, redirect_uri: REDIRECT, code_verifier: auth.verifier },
    client.secret ? { basic: client } : { none: client.id },
  )
  expect(tokens.status, JSON.stringify(tokens.body)).toBe(200)
  return { tokens, bearer, auth }
}

// --- client assertions (RFC 7523): private_key_jwt and client_secret_jwt ---------

import { createHmac, createSign, generateKeyPairSync, randomUUID, type KeyObject } from 'node:crypto'

export const ASSERTION_TYPE = 'urn:ietf:params:oauth:client-assertion-type:jwt-bearer'
/** The issuer the stack advertises; an assertion names it as its audience. */
export const ISSUER = 'http://api.e2e.localhost:8081'

export interface Keys {
  privateKey: KeyObject
  jwk: Record<string, unknown>
}

export function rsaKeys(kid = 'qa-key-1'): Keys {
  const { publicKey, privateKey } = generateKeyPairSync('rsa', { modulusLength: 2048 })
  return { privateKey, jwk: { ...publicKey.export({ format: 'jwk' }), kid, use: 'sig', alg: 'RS256' } }
}

export interface AssertionOptions {
  clientId: string
  aud?: string
  jti?: string
  iss?: string
  sub?: string
  expInSeconds?: number
  alg?: 'RS256' | 'HS256'
  key?: KeyObject
  secret?: string
  kid?: string
}

/** A signed client assertion JWT. */
export function clientAssertion(o: AssertionOptions): string {
  const now = Math.floor(Date.now() / 1000)
  const alg = o.alg ?? 'RS256'
  const header = b64url(JSON.stringify({ alg, typ: 'JWT', ...(o.kid && { kid: o.kid }) }))
  const claims = b64url(
    JSON.stringify({ iss: o.iss ?? o.clientId, sub: o.sub ?? o.clientId, aud: o.aud ?? ISSUER, jti: o.jti ?? randomUUID(), iat: now, exp: now + (o.expInSeconds ?? 120) }),
  )
  const input = `${header}.${claims}`
  const signature =
    alg === 'RS256' ? createSign('RSA-SHA256').update(input).sign(o.key!) : createHmac('sha256', o.secret!).update(input).digest()
  return `${input}.${b64url(signature)}`
}
