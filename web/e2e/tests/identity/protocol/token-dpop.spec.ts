import { createHash, createSign, generateKeyPairSync, randomUUID } from 'node:crypto'
import { expect, test } from '../../../lib/qa/fixtures'
import { api, IDENTITY_API } from '../../../lib/stack'
import { authorize, b64url, createClient, decodeJwt, ip, ISSUER, REDIRECT, signIn } from './protocol'

// P-OAU-74, P-OAU-75: DPoP on the token endpoint (RFC 9449; inventory §32 row 6,
// "optional DPoP header", nonce gate §8) for a client registered with dpop_required.

test.describe.configure({ timeout: 90_000 })

function dpopKey() {
  const { publicKey, privateKey } = generateKeyPairSync('ec', { namedCurve: 'P-256' })
  const jwk = publicKey.export({ format: 'jwk' }) as { kty: string; crv: string; x: string; y: string }
  const thumbprint = b64url(createHash('sha256').update(JSON.stringify({ crv: jwk.crv, kty: jwk.kty, x: jwk.x, y: jwk.y })).digest())
  return { privateKey, jwk, thumbprint }
}

function proof(key: ReturnType<typeof dpopKey>, o: { htm?: string; htu?: string; nonce?: string; jti?: string; ath?: string } = {}) {
  const header = b64url(JSON.stringify({ typ: 'dpop+jwt', alg: 'ES256', jwk: key.jwk }))
  const claims = b64url(
    JSON.stringify({ htm: o.htm ?? 'POST', htu: o.htu ?? `${ISSUER}/api/v1/oauth/token`, iat: Math.floor(Date.now() / 1000), jti: o.jti ?? randomUUID(), ...(o.nonce && { nonce: o.nonce }), ...(o.ath && { ath: o.ath }) }),
  )
  const signature = createSign('SHA256').update(`${header}.${claims}`).sign({ key: key.privateKey, dsaEncoding: 'ieee-p1363' })
  return `${header}.${claims}.${b64url(signature)}`
}

test.describe('token: DPoP', () => {
  test('P-OAU-74 a dpop_required client: no proof is refused, the first proof is answered with a nonce, the retry binds the token to the key', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { extra: { dpop_required: true } })
    const key = dpopKey()
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-dp' }), client.id)
    const exchange = async (dpop?: string) => {
      const a = await authorize(ctx, bearer, client.id)
      const res = await ctx.post('/api/v1/oauth/token', {
        form: { grant_type: 'authorization_code', code: a.code, redirect_uri: REDIRECT, code_verifier: a.verifier },
        headers: { ...ip(), Authorization: `Basic ${Buffer.from(`${client.id}:${client.secret}`).toString('base64')}`, ...(dpop && { DPoP: dpop }) },
      })
      return { status: res.status(), headers: res.headers(), body: (await res.json()) as Record<string, any> } // eslint-disable-line @typescript-eslint/no-explicit-any
    }

    const bare = await exchange()
    expect(bare.status, JSON.stringify(bare.body)).toBe(400)
    expect(['invalid_dpop_proof', 'use_dpop_nonce', 'invalid_request']).toContain(bare.body.error)
    expect(bare.body).not.toHaveProperty('access_token')

    const first = await exchange(proof(key))
    expect(first.status, JSON.stringify(first.body)).toBe(400)
    expect(first.body.error).toBe('use_dpop_nonce') // RFC 9449 §8
    const nonce = first.headers['dpop-nonce']
    expect(nonce, 'the server hands out a nonce').toBeTruthy()

    const ok = await exchange(proof(key, { nonce }))
    expect(ok.status, JSON.stringify(ok.body)).toBe(200)
    expect(ok.body.token_type).toBe('DPoP')
    expect(decodeJwt(ok.body.access_token).claims.cnf).toEqual({ jkt: key.thumbprint })
    await ctx.dispose()
  })

  test('P-OAU-75 proof checks: a wrong method, another URL, a replayed jti and a made-up nonce are refused', async ({ operator, readyUser }) => {
    const ctx = await api(IDENTITY_API)
    const client = await createClient(operator, { extra: { dpop_required: true } })
    const key = dpopKey()
    const bearer = await signIn(ctx, await readyUser({ label: 'qa-dq' }), client.id)
    const basic = `Basic ${Buffer.from(`${client.id}:${client.secret}`).toString('base64')}`
    const attempt = async (dpop: string) => {
      const a = await authorize(ctx, bearer, client.id)
      const res = await ctx.post('/api/v1/oauth/token', {
        form: { grant_type: 'authorization_code', code: a.code, redirect_uri: REDIRECT, code_verifier: a.verifier },
        headers: { ...ip(), Authorization: basic, DPoP: dpop },
      })
      return { status: res.status(), headers: res.headers(), body: (await res.json()) as Record<string, any> } // eslint-disable-line @typescript-eslint/no-explicit-any
    }
    const nonce = (await attempt(proof(key))).headers['dpop-nonce']
    for (const [label, dpop] of [
      ['wrong htm', proof(key, { nonce, htm: 'GET' })],
      ['wrong htu', proof(key, { nonce, htu: 'https://evil.example/token' })],
      ['made-up nonce', proof(key, { nonce: 'made-up-nonce' })],
      ['not a JWT', 'garbage'],
    ] as const) {
      const res = await attempt(dpop)
      expect(res.status, `${label}: ${JSON.stringify(res.body)}`).toBe(400)
      expect(res.body, label).not.toHaveProperty('access_token')
    }
    const jti = randomUUID()
    expect((await attempt(proof(key, { nonce, jti }))).status).toBe(200)
    const replay = await attempt(proof(key, { nonce, jti }))
    expect(replay.status, 'a proof is single use').toBe(400)
    expect(replay.body).not.toHaveProperty('access_token')
    await ctx.dispose()
  })
})
