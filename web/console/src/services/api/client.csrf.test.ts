import { describe, it, expect, afterEach, vi } from 'vitest'
import type { AxiosAdapter, InternalAxiosRequestConfig } from 'axios'
import { get, post, put, deleteRequest, ensureCsrfToken } from './client'
import { API_CONFIG } from './config'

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
