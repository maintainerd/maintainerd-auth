import { createHash, randomBytes } from 'node:crypto'
import { expect, type Page } from '@playwright/test'
import { RP } from './seed'
import { api, IDENTITY, IDENTITY_API } from './stack'

// Drives the stand-in relying party (lib/seed.ts RP): the browser is sent to the
// authorization endpoint and back, and the code is exchanged from the runner as
// a backend would. Public client + PKCE S256 (RFC 7636).

const b64url = (b: Buffer) => b.toString('base64url')

export interface IdTokenClaims {
  sub: string
  acr?: string
  amr?: string[]
  auth_time?: number
  nonce?: string
  [claim: string]: unknown
}

export class RelyingParty {
  private verifier = ''
  private state = ''
  private nonce = ''

  constructor(
    private readonly page: Page,
    readonly clientId: string,
    /** Where the relying party lives: RP, or OTHER_RP on another domain. */
    private readonly origin: string = RP,
  ) {}

  /** Navigates to the authorization endpoint (OIDC Core 3.1.2.1). */
  async authorize(extra: Record<string, string> = {}): Promise<void> {
    this.verifier = b64url(randomBytes(48))
    this.state = b64url(randomBytes(16))
    this.nonce = b64url(randomBytes(16))
    const query = new URLSearchParams({
      response_type: 'code',
      client_id: this.clientId,
      redirect_uri: `${this.origin}/cb`,
      scope: 'openid profile email',
      state: this.state,
      nonce: this.nonce,
      code_challenge: b64url(createHash('sha256').update(this.verifier).digest()),
      code_challenge_method: 'S256',
      ...extra,
    })
    await this.page.goto(`${IDENTITY}/oauth/authorize?${query}`)
  }

  /** Waits for the redirect back and returns its query, state checked. */
  async callback(): Promise<URLSearchParams> {
    await expect(this.page).toHaveURL(new RegExp(`^${this.origin}/cb\\?`))
    const params = new URL(this.page.url()).searchParams
    expect(params.get('state')).toBe(this.state)
    return params
  }

  /** Waits for the callback and exchanges its code; returns the ID token claims. */
  async signedIn(): Promise<{ idToken: string; claims: IdTokenClaims }> {
    const params = await this.callback()
    const code = params.get('code')
    expect(code, `callback carried no code: ${params}`).toBeTruthy()
    const ctx = await api(IDENTITY_API)
    const res = await ctx.post('/api/v1/oauth/token', {
      form: {
        grant_type: 'authorization_code',
        code: code!,
        redirect_uri: `${this.origin}/cb`,
        client_id: this.clientId,
        code_verifier: this.verifier,
      },
    })
    const body = await res.json()
    await ctx.dispose()
    expect(res.ok(), JSON.stringify(body)).toBe(true)
    const idToken = body.id_token as string
    const claims = JSON.parse(Buffer.from(idToken.split('.')[1], 'base64url').toString()) as IdTokenClaims
    expect(claims.nonce).toBe(this.nonce)
    return { idToken, claims }
  }
}
