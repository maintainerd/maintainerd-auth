import { describe, it, expect, afterEach, vi } from 'vitest'
import type { AxiosAdapter, InternalAxiosRequestConfig } from 'axios'
import { http, HttpResponse } from 'msw'
import { server, setupMswServer } from '@/test/msw'
import { ApiError, get, post, put, deleteRequest, ensureCsrfToken } from './client'
import { API_CONFIG } from './config'

setupMswServer()

// Captures the outgoing request config instead of sending it.
function capture() {
  const seen: InternalAxiosRequestConfig[] = []
  const adapter: AxiosAdapter = async (config) => {
    seen.push(config)
    return { data: { success: true }, status: 200, statusText: 'OK', headers: {}, config }
  }
  return { seen, adapter }
}

// jsdom refuses to store a __Host- cookie on its http origin, so stub the jar.
function setCookie(value: string | null) {
  vi.spyOn(document, 'cookie', 'get').mockReturnValue(value === null ? '' : `other=1; __Host-csrf=${value}`)
}

describe('CSRF double-submit header (UIX-001)', () => {
  afterEach(() => vi.restoreAllMocks())

  it('echoes __Host-csrf as X-CSRF-Token on unsafe methods', async () => {
    setCookie('tok-123')
    const { seen, adapter } = capture()
    await post('/x', {}, { adapter })
    await put('/x', {}, { adapter })
    await deleteRequest('/x', { adapter })
    expect(seen.map((c) => c.headers.get('X-CSRF-Token'))).toEqual(['tok-123', 'tok-123', 'tok-123'])
  })

  it('does not send the header on safe methods', async () => {
    setCookie('tok-123')
    const { seen, adapter } = capture()
    await get('/x', { adapter })
    expect(seen[0].headers.get('X-CSRF-Token')).toBeFalsy()
  })

  it('sends nothing when there is no CSRF cookie', async () => {
    setCookie(null)
    const { seen, adapter } = capture()
    await post('/x', {}, { adapter })
    expect(seen[0].headers.get('X-CSRF-Token')).toBeFalsy()
  })

  it('still sends it to this host on another port (cookies ignore ports)', async () => {
    setCookie('tok-123')
    const { seen, adapter } = capture()
    await post(`${window.location.protocol}//${window.location.hostname}:9443/x`, {}, { adapter })
    expect(seen[0].headers.get('X-CSRF-Token')).toBe('tok-123')
  })

  it('never sends the token to another host', async () => {
    setCookie('tok-123')
    const { seen, adapter } = capture()
    await post('https://evil.example/collect', {}, { adapter })
    expect(seen[0].headers.get('X-CSRF-Token')).toBeFalsy()
  })

  it('ensureCsrfToken probes a public CSRF-protected GET only when the cookie is missing', async () => {
    setCookie(null)
    const { seen, adapter } = capture()
    await ensureCsrfToken({ adapter })
    expect(seen).toHaveLength(1)
    expect(seen[0].method).toBe('get')
    expect(seen[0].baseURL).toBe(API_CONFIG.PUBLIC_BASE_URL)

    setCookie('tok-123')
    await ensureCsrfToken({ adapter })
    expect(seen).toHaveLength(1)
  })
})

// TST-022 case 6: the server's double-submit check (middleware/csrf.go) answers
// 403 "CSRF validation failed" when the header is missing; the caller gets that
// error, and the client neither re-authenticates nor retries.
describe('the server CSRF 403 (TST-022 case 6)', () => {
  afterEach(() => vi.restoreAllMocks())

  it('is surfaced as an ApiError with the server message, after one request', async () => {
    setCookie(null)
    const seen: (string | null)[] = []
    server.use(http.post('*/api/v1/users', ({ request }) => {
      const token = request.headers.get('X-CSRF-Token')
      seen.push(token)
      return token
        ? HttpResponse.json({ success: true, data: {} })
        : HttpResponse.json({ success: false, error: 'CSRF validation failed' }, { status: 403 })
    }))

    const failure = await post('/users', {}).catch((err: unknown) => err)
    expect(failure).toBeInstanceOf(ApiError)
    expect(failure).toMatchObject({ status: 403, message: 'CSRF validation failed' })
    expect(seen).toEqual([null])
  })
})
