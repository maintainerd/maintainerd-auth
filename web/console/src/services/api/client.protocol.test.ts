import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server, setupMswServer } from '@/test/msw'

/**
 * The public-plane client (UIX-014): token exchange, /logout and SAML SP
 * metadata. Same error parsing and CSRF header as the control plane, none of
 * its session recovery or step-up handling.
 */
setupMswServer()

const reload = vi.fn()
const replace = vi.fn()
let client: typeof import('./client')
// Fresh with the client, so listeners register on the instance it calls.
let errors: typeof import('./errors')
let stepUp: typeof import('./stepUp')

const PUBLIC = '*/public-api/api/v1'

async function freshClient() {
  vi.resetModules()
  vi.stubGlobal('location', {
    pathname: '/dashboard',
    reload,
    replace,
    origin: window.location.origin,
    href: `${window.location.origin}/dashboard`,
    hostname: window.location.hostname,
  })
  client = await import('./client')
  errors = await import('./errors')
  stepUp = await import('./stepUp')
  client.setBootstrapSettled(true)
}

async function failure(promise: Promise<unknown>) {
  try {
    await promise
  } catch (error) {
    return error as InstanceType<typeof client.ApiError>
  }
  throw new Error('expected the request to fail')
}

describe('protocolClient', () => {
  beforeEach(async () => {
    reload.mockClear()
    replace.mockClear()
    window.sessionStorage.clear()
    await freshClient()
  })
  afterEach(() => vi.unstubAllGlobals())

  it('sends requests to the public plane', async () => {
    server.use(http.get(`${PUBLIC}/ping`, () => HttpResponse.json({ ok: true })))
    const response = await client.protocolClient.get('/ping')
    expect(response.data).toEqual({ ok: true })
  })

  it('reads an RFC 6749 error body: the code from `error`, the message from `error_description`', async () => {
    server.use(
      http.post(`${PUBLIC}/oauth/token`, () =>
        HttpResponse.json({ error: 'invalid_grant', error_description: 'The code has expired.' }, { status: 400 }),
      ),
    )
    const error = await failure(client.protocolClient.post('/oauth/token', {}))
    expect(error).toBeInstanceOf(client.ApiError)
    expect(error.status).toBe(400)
    expect(error.code).toBe('invalid_grant')
    expect(error.message).toBe('The code has expired.')
    expect(error.serverMessage).toBe('The code has expired.')
  })

  it('falls back to the per-status message and marks it as not the server sentence', async () => {
    server.use(http.get(`${PUBLIC}/federation/saml/metadata/x`, () => new HttpResponse(null, { status: 404 })))
    const error = await failure(client.protocolClient.get('/federation/saml/metadata/x'))
    expect(error.status).toBe(404)
    expect(error.message).not.toMatch(/404/)
    expect(error.message).not.toBe('')
    expect(error.serverMessage).toBeUndefined()
  })

  it('reports a network failure as NETWORK_ERROR', async () => {
    server.use(http.get(`${PUBLIC}/ping`, () => HttpResponse.error()))
    const error = await failure(client.protocolClient.get('/ping'))
    expect(error.code).toBe('NETWORK_ERROR')
    expect(error.status).toBe(0)
  })

  it('carries Retry-After on a 429', async () => {
    server.use(
      http.post(`${PUBLIC}/oauth/token`, () =>
        HttpResponse.json({}, { status: 429, headers: { 'Retry-After': '30' } }),
      ),
    )
    const error = await failure(client.protocolClient.post('/oauth/token', {}))
    expect(error.status).toBe(429)
    expect(error.retryAfter).toBe(30)
  })

  it('reports a suspended tenant like the control plane does', async () => {
    const listener = vi.fn()
    const unsubscribe = errors.onTenantUnavailable(listener)
    server.use(
      http.post(`${PUBLIC}/logout`, () =>
        HttpResponse.json({ error: 'Tenant is suspended', code: 'tenant_unavailable' }, { status: 403 }),
      ),
    )
    await failure(client.protocolClient.post('/logout', {}))
    unsubscribe()
    expect(listener).toHaveBeenCalledWith('tenant_unavailable')
  })

  it('does not treat a 401 as a lapsed console session', async () => {
    server.use(http.post(`${PUBLIC}/oauth/token`, () => HttpResponse.json({ error: 'invalid_client', error_description: 'Unknown client.' }, { status: 401 })))
    const error = await failure(client.protocolClient.post('/oauth/token', {}))
    expect(error.status).toBe(401)
    expect(reload).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
  })

  it('does not start a step-up ceremony on 403 step_up_required', async () => {
    const handler = vi.fn().mockResolvedValue(undefined)
    const unregister = stepUp.registerStepUpHandler(handler)
    server.use(http.post(`${PUBLIC}/logout`, () => HttpResponse.json({ error: 'elevate', code: 'step_up_required' }, { status: 403 })))
    const error = await failure(client.protocolClient.post('/logout', {}))
    unregister()
    expect(handler).not.toHaveBeenCalled()
    expect(error.code).toBe('step_up_required')
  })

  it('echoes the CSRF cookie on unsafe requests', async () => {
    vi.spyOn(document, 'cookie', 'get').mockReturnValue('__Host-csrf=tok-9')
    let header: string | null = null
    server.use(
      http.post(`${PUBLIC}/logout`, ({ request }) => {
        header = request.headers.get('X-CSRF-Token')
        return HttpResponse.json({ success: true })
      }),
    )
    await client.protocolClient.post('/logout', {})
    expect(header).toBe('tok-9')
    vi.restoreAllMocks()
  })
})
