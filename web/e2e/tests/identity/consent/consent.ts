import { createHash, randomBytes } from 'node:crypto'
import { expect, type APIRequestContext, type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'
import { RP } from '../../../lib/seed'
import { api, IDENTITY, IDENTITY_API } from '../../../lib/stack'
import { uniqueName } from '../../../lib/qa/fixtures'

// Helpers owned by the identity Consent and grants lane: a relying-party client
// per test (so each test has its own grant state) and the authorization-code
// leg that returns the whole token response.

const b64url = (b: Buffer) => b.toString('base64url')

export const DEVICE_GRANT = 'urn:ietf:params:oauth:grant-type:device_code'
export const CIBA_GRANT = 'urn:openid:params:grant-type:ciba'

export interface TestClient {
  /** The public client_id (the `identifier`). */
  clientId: string
  /** The display name shown on the consent screen. */
  displayName: string
}

export interface ClientOptions {
  requireConsent?: boolean
  grantTypes?: string[]
  scopes?: string[]
}

let providerId = ''

/** A public (SPA, PKCE) client on the RP origin, with its own consent setting. */
export async function createClient(operator: Operator, opts: ClientOptions = {}): Promise<TestClient> {
  if (!providerId) {
    const rows = await operator.api<{ rows: { identity_provider_id: string }[] }>('GET', '/api/v1/identity_providers?page=1&limit=10')
    providerId = rows.rows[0].identity_provider_id
  }
  const name = uniqueName('qa-con')
  const displayName = `QA ${name}`
  const created = await operator.api<{ client: { client_id: string; identifier: string } }>('POST', '/api/v1/clients', {
    name,
    display_name: displayName,
    client_type: 'spa',
    domain: new URL(RP).hostname,
    status: 'active',
    identity_provider_id: providerId,
    config: {
      grant_types: opts.grantTypes ?? ['authorization_code', 'refresh_token'],
      token_endpoint_auth_method: 'none',
      allowed_scopes: opts.scopes ?? ['openid', 'profile', 'email'],
      require_consent: opts.requireConsent ?? true,
    },
  })
  for (const [type, uri] of [
    ['redirect_uri', `${RP}/cb`],
    ['logout_uri', `${RP}/logged-out`],
  ]) {
    await operator.api('POST', `/api/v1/clients/${created.client.client_id}/uris`, { uri, type })
  }
  return { clientId: created.client.identifier, displayName }
}

export interface TokenResponse {
  access_token: string
  id_token?: string
  refresh_token?: string
  [key: string]: unknown
}

/** A relying party's authorization-code + PKCE leg for one client. */
export class CodeFlow {
  private verifier = b64url(randomBytes(48))
  readonly state = b64url(randomBytes(16))

  constructor(
    private readonly page: Page,
    readonly clientId: string,
    private readonly scope = 'openid profile email',
  ) {}

  async authorize(): Promise<void> {
    this.verifier = b64url(randomBytes(48))
    const query = new URLSearchParams({
      response_type: 'code',
      client_id: this.clientId,
      redirect_uri: `${RP}/cb`,
      scope: this.scope,
      state: this.state,
      nonce: b64url(randomBytes(16)),
      code_challenge: b64url(createHash('sha256').update(this.verifier).digest()),
      code_challenge_method: 'S256',
    })
    await this.page.goto(`${IDENTITY}/oauth/authorize?${query}`)
  }

  /** The redirect back to the relying party: its query, state checked. */
  async callback(): Promise<URLSearchParams> {
    await expect(this.page).toHaveURL(new RegExp(`^${RP}/cb\\?`))
    const params = new URL(this.page.url()).searchParams
    expect(params.get('state')).toBe(this.state)
    return params
  }

  /** Exchanges the callback's code from the runner, as a backend would. */
  async tokens(): Promise<TokenResponse> {
    const code = (await this.callback()).get('code')
    expect(code, 'the callback carried no code').toBeTruthy()
    const ctx = await api(IDENTITY_API)
    try {
      const res = await ctx.post('/api/v1/oauth/token', {
        form: { grant_type: 'authorization_code', code: code!, redirect_uri: `${RP}/cb`, client_id: this.clientId, code_verifier: this.verifier },
      })
      const body = (await res.json()) as TokenResponse
      expect(res.ok(), JSON.stringify(body)).toBe(true)
      return body
    } finally {
      await ctx.dispose()
    }
  }
}

/** POST /oauth/token (form-encoded) from the runner; the status and the body. */
export async function tokenRequest(form: Record<string, string>): Promise<{ status: number; body: Record<string, unknown> }> {
  const ctx = await api(IDENTITY_API)
  try {
    const res = await ctx.post('/api/v1/oauth/token', { form })
    return { status: res.status(), body: (await res.json()) as Record<string, unknown> }
  } finally {
    await ctx.dispose()
  }
}

/** POST to a client-authenticated endpoint (public client: client_id in the form). */
export async function clientPost(path: string, form: Record<string, string>): Promise<{ status: number; body: Record<string, unknown> }> {
  const ctx: APIRequestContext = await api(IDENTITY_API)
  try {
    const res = await ctx.post(path, { form })
    return { status: res.status(), body: (await res.json()) as Record<string, unknown> }
  } finally {
    await ctx.dispose()
  }
}

export interface DeviceRequest {
  deviceCode: string
  userCode: string
}

/** Starts a device authorization (RFC 8628 §3.1) for a public client. */
export async function startDevice(clientId: string, scope = 'openid profile'): Promise<DeviceRequest> {
  const res = await clientPost('/api/v1/oauth/device_authorization', { client_id: clientId, scope })
  expect(res.status, JSON.stringify(res.body)).toBe(200)
  return { deviceCode: String(res.body.device_code), userCode: String(res.body.user_code) }
}

/** One poll of the token endpoint with the device code. */
export function pollDevice(clientId: string, deviceCode: string) {
  return tokenRequest({ grant_type: DEVICE_GRANT, device_code: deviceCode, client_id: clientId })
}

export interface CibaRequest {
  authReqId: string
}

/** Starts a CIBA request (poll mode) for the user with this email. */
export async function startCiba(clientId: string, email: string, bindingMessage?: string): Promise<CibaRequest> {
  const res = await clientPost('/api/v1/oauth/ciba', {
    client_id: clientId,
    scope: 'openid',
    login_hint: email,
    ...(bindingMessage && { binding_message: bindingMessage }),
  })
  expect(res.status, JSON.stringify(res.body)).toBe(200)
  return { authReqId: String(res.body.auth_req_id) }
}

/** One poll of the token endpoint with the CIBA auth_req_id. */
export function pollCiba(clientId: string, authReqId: string) {
  return tokenRequest({ grant_type: CIBA_GRANT, auth_req_id: authReqId, client_id: clientId })
}

/**
 * A form-encoded POST from the page with its session cookie and CSRF header:
 * what the device and CIBA screens send (pageFetch sends JSON, which these
 * handlers do not read).
 */
export async function pageForm(page: Page, url: string, fields: Record<string, string>): Promise<{ status: number; body: unknown }> {
  return page.evaluate(
    async ({ url, fields }) => {
      const csrf = document.cookie.split('; ').find((c) => c.startsWith('__Host-csrf='))?.split('=')[1]
      const res = await fetch(url, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded', ...(csrf && { 'X-CSRF-Token': decodeURIComponent(csrf) }) },
        body: new URLSearchParams(fields).toString(),
      })
      const text = await res.text()
      try {
        return { status: res.status, body: JSON.parse(text) as unknown }
      } catch {
        return { status: res.status, body: text }
      }
    },
    { url, fields },
  )
}
