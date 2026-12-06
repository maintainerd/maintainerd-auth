import { afterEach, describe, expect, it, vi } from 'vitest'
import { AxiosError, type AxiosAdapter, type InternalAxiosRequestConfig } from 'axios'
import { ApiError, deleteRequest, get, post, put } from './client'

// TST-022 cases 6 and 7: the CSRF double-submit wiring.

// Captures the outgoing request config instead of sending it.
function capture() {
  const seen: InternalAxiosRequestConfig[] = []
  const adapter: AxiosAdapter = async (config) => {
    seen.push(config)
    return { data: { success: true, data: {} }, status: 200, statusText: 'OK', headers: {}, config }
  }
  return { seen, adapter }
}

// jsdom refuses to store a __Host- cookie on its http origin, so stub the jar.
function setCookie(value: string | null) {
  vi.spyOn(document, 'cookie', 'get').mockReturnValue(value === null ? '' : `other=1; __Host-csrf=${value}`)
}

describe('CSRF double-submit header', () => {
  afterEach(() => vi.restoreAllMocks())

  it('echoes __Host-csrf as X-CSRF-Token on unsafe methods', async () => {
    setCookie('tok-123')
    const { seen, adapter } = capture()
    await post('/x', {}, { adapter })
    await put('/x', {}, { adapter })
    await deleteRequest('/x', { adapter })
    expect(seen.map((c) => c.headers.get('X-CSRF-Token'))).toEqual(['tok-123', 'tok-123', 'tok-123'])
  })

  it('sends no header on a safe method', async () => {
    setCookie('tok-123')
    const { seen, adapter } = capture()
    await get('/x', { adapter })
    expect(seen[0].headers.get('X-CSRF-Token')).toBeFalsy()
  })

  it('sends no header when there is no CSRF cookie', async () => {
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
})

// Case 6: the server's double-submit check (middleware/csrf.go) answers 403
// "CSRF validation failed" when the header is missing. The caller gets that
// error; the client neither refreshes, steps up nor retries.
describe('the server CSRF 403', () => {
  afterEach(() => vi.restoreAllMocks())

  it('is surfaced as an ApiError with the server message, after one request', async () => {
    setCookie(null)
    const seen: InternalAxiosRequestConfig[] = []
    const adapter: AxiosAdapter = async (config) => {
      seen.push(config)
      if (config.headers.get('X-CSRF-Token')) return { data: { success: true, data: {} }, status: 200, statusText: 'OK', headers: {}, config }
      const response = { data: { success: false, error: 'CSRF validation failed' }, status: 403, statusText: 'Forbidden', headers: {}, config }
      throw new AxiosError('Request failed with status code 403', AxiosError.ERR_BAD_REQUEST, config, null, response)
    }

    const failure = await post('/account/profile', {}, { adapter }).catch((err: unknown) => err)
    expect(failure).toBeInstanceOf(ApiError)
    expect(failure).toMatchObject({ status: 403, message: 'CSRF validation failed' })
    expect(seen).toHaveLength(1)
  })
})
