/**
 * UIX-104 / UIX-107: one error model. The interceptor reads both error shapes
 * into a typed code plus a human sentence, and a throttle or lockout never
 * navigates by itself.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AxiosError, type AxiosAdapter, type InternalAxiosRequestConfig } from 'axios'
import { ApiError, axiosInstance, deleteRequest, get, post, put, setLimitRedirectHandler } from './client'
import { registerStepUpHandler } from './stepUp'
import { API_ENDPOINTS } from './config'

function failWith(status: number, data: unknown, headers: Record<string, string> = {}): AxiosAdapter {
  return async (config: InternalAxiosRequestConfig) => {
    throw new AxiosError('failed', 'ERR_BAD_RESPONSE', config, null, {
      status, statusText: '', data, headers, config,
    })
  }
}

async function failure(status: number, data: unknown, headers?: Record<string, string>): Promise<ApiError> {
  try {
    await get('/oauth/authorize', { adapter: failWith(status, data, headers) })
  } catch (err) {
    return err as ApiError
  }
  throw new Error('expected a rejection')
}

afterEach(() => setLimitRedirectHandler(null))

describe('API error model', () => {
  it('RFC 6749 body: code from error, message from error_description', async () => {
    const err = await failure(400, { error: 'invalid_request', error_description: 'client_id is not registered for this host', request_id: 'r-1' })
    expect(err.code).toBe('invalid_request')
    expect(err.message).toBe('client_id is not registered for this host')
    expect(err.requestId).toBe('r-1')
  })

  it('RFC 6749 body without a description: user copy, never the bare code', async () => {
    const err = await failure(403, { error: 'step_up_required' })
    expect(err.code).toBe('step_up_required')
    expect(err.message).not.toBe('step_up_required')
    expect(err.message).toMatch(/two-step verification/i)
  })

  it('app envelope: the sentence and the typed code', async () => {
    const err = await failure(401, { success: false, error: 'email is not verified', code: 'email_not_verified' })
    expect(err.code).toBe('email_not_verified')
    expect(err.message).toBe('Email is not verified')
  })

  it('empty body: a status sentence', async () => {
    const err = await failure(500, undefined)
    expect(err.code).toBeUndefined()
    expect(err.message).toMatch(/something went wrong/i)
  })

  it('429 rejects with rate_limited and Retry-After, and does not navigate', async () => {
    const handler = vi.fn()
    setLimitRedirectHandler(handler)
    const err = await failure(429, { success: false, error: 'too many' }, { 'retry-after': '30' })
    expect(err.code).toBe('rate_limited')
    expect(err.retryAfter).toBe(30)
    expect(handler).not.toHaveBeenCalled()
  })

  // AUN-025: the server answers a lockout as 429 + code account_locked.
  it('429 with code account_locked rejects with account_locked, not rate_limited', async () => {
    const handler = vi.fn()
    setLimitRedirectHandler(handler)
    const err = await failure(429, { success: false, error: 'locked', code: 'account_locked' }, { 'retry-after': '1800' })
    expect(err.code).toBe('account_locked')
    expect(err.status).toBe(429)
    expect(err.retryAfter).toBe(1800)
    expect(handler).not.toHaveBeenCalled()
  })

  it('423 rejects with account_locked and does not navigate', async () => {
    const handler = vi.fn()
    setLimitRedirectHandler(handler)
    const err = await failure(423, {})
    expect(err.code).toBe('account_locked')
    expect(handler).not.toHaveBeenCalled()
  })

  it('tenant_unavailable goes to the status page, replayed if seen before registration', async () => {
    setLimitRedirectHandler(null)
    await failure(403, { success: false, error: 'This organization is not available.', code: 'tenant_unavailable' })
    const handler = vi.fn()
    setLimitRedirectHandler(handler)
    expect(handler).toHaveBeenCalledWith({ kind: 'tenant_unavailable' })
  })

  it('maintenance hands over the message of the tenant and the end of the window', async () => {
    const handler = vi.fn()
    setLimitRedirectHandler(handler)
    const before = Date.now()
    await failure(503, { success: false, error: 'Back at 5', code: 'maintenance_mode' }, { 'retry-after': '60' })
    expect(handler).toHaveBeenLastCalledWith({ kind: 'maintenance', message: 'Back at 5', until: expect.any(Number) })
    expect(handler.mock.lastCall![0].until).toBeGreaterThanOrEqual(before + 60_000)
    await failure(503, { success: false, error: 'Back soon', code: 'maintenance_mode' })
    expect(handler).toHaveBeenLastCalledWith({ kind: 'maintenance', message: 'Back soon', until: undefined })
  })

  // UIX-118: an expired session refreshes once and the request is retried.
  it('401 refreshes once and retries the request', async () => {
    const seen: string[] = []
    let accountCalls = 0
    const original = axiosInstance.defaults.adapter
    axiosInstance.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
      seen.push(config.url ?? '')
      if (config.url === '/account' && accountCalls++ === 0) {
        throw new AxiosError('expired', 'ERR_BAD_RESPONSE', config, null, { status: 401, statusText: '', data: { success: false, error: 'expired' }, headers: {}, config })
      }
      return { status: 200, statusText: 'OK', data: { success: true, data: { ok: true } }, headers: {}, config }
    }
    try {
      await expect(get('/account')).resolves.toEqual({ success: true, data: { ok: true } })
      expect(seen).toEqual(['/account', '/refresh-token', '/account'])
    } finally {
      axiosInstance.defaults.adapter = original
    }
  })

  it('401 about what was sent, not the session, is not sent again (AUN-031)', async () => {
    const seen: string[] = []
    const original = axiosInstance.defaults.adapter
    axiosInstance.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
      seen.push(config.url ?? '')
      throw new AxiosError('wrong', 'ERR_BAD_RESPONSE', config, null, { status: 401, statusText: '', data: { success: false, error: 'invalid current password', code: 'invalid_password' }, headers: {}, config })
    }
    try {
      await expect(get('/account/password')).rejects.toMatchObject({ code: 'invalid_password' })
      expect(seen).toEqual(['/account/password'])
    } finally {
      axiosInstance.defaults.adapter = original
    }
  })

  // UIX-118: a step_up_required refusal runs the step-up once and retries.
  // UIX-114: the elevated token rides the session cookie, so the retry carries
  // no Authorization header and page script never holds the token.
  it('403 step_up_required steps up and retries on the session cookie', async () => {
    let elevated = false
    const unregister = registerStepUpHandler(async () => { elevated = true })
    const auth: (string | undefined)[] = []
    const original = axiosInstance.defaults.adapter
    axiosInstance.defaults.adapter = async (config: InternalAxiosRequestConfig) => {
      auth.push(config.headers?.Authorization as string | undefined)
      if (!elevated) {
        throw new AxiosError('step up', 'ERR_BAD_RESPONSE', config, null, { status: 403, statusText: '', data: { success: false, error: 'Step-up required', code: 'step_up_required' }, headers: {}, config })
      }
      return { status: 200, statusText: 'OK', data: { success: true }, headers: {}, config }
    }
    try {
      await expect(get('/account/sessions')).resolves.toEqual({ success: true })
      expect(auth).toEqual([undefined, undefined])
    } finally {
      axiosInstance.defaults.adapter = original
      unregister()
    }
  })

  // TST-022 case 12 (client.ts at 90 %): the remaining branches of the error model.
  it.each([
    [400, 'The request was invalid. Please check your input and try again.'],
    [401, 'Your session has expired or your credentials are invalid. Please sign in again.'],
    [403, "You don't have permission to perform this action."],
    [404, 'The requested resource could not be found.'],
    [409, 'This action conflicts with the current state. Please refresh and try again.'],
    [422, 'Some of the information provided is invalid. Please review and try again.'],
    [418, 'Something went wrong. Please try again.'],
  ])('a %i with no message reads as its status sentence', async (status, sentence) => {
    // The sign-in endpoint, so a 401 does not try a refresh over the network.
    const err = await get<never>(API_ENDPOINTS.AUTH.LOGIN, { adapter: failWith(status, { success: false }) }).catch((e: unknown) => e as ApiError)
    expect(err.status).toBe(status)
    expect(err.message).toBe(sentence)
  })

  it('429 with an HTTP-date Retry-After waits until that date; an unreadable one is ignored', async () => {
    vi.useFakeTimers({ now: new Date('2026-12-06T10:00:00Z'), toFake: ['Date'] })
    try {
      const dated = await failure(429, {}, { 'retry-after': 'Sun, 06 Dec 2026 10:01:30 GMT' })
      expect(dated.retryAfter).toBe(90)
      expect(dated.message).toBe('Too many attempts. Wait 90 seconds and try again.')
      const past = await failure(429, {}, { 'retry-after': 'Sun, 06 Dec 2026 09:00:00 GMT' })
      expect(past.retryAfter).toBe(0)
    } finally {
      vi.useRealTimers()
    }
    const unreadable = await failure(429, {}, { 'retry-after': 'soon' })
    expect(unreadable.retryAfter).toBeUndefined()
    expect(unreadable.message).toBe('Too many attempts. Wait a short while and try again.')
  })

  it('503 maintenance_mode goes to the maintenance page with the server sentence; another 503 does not', async () => {
    const handler = vi.fn()
    setLimitRedirectHandler(handler)
    const err = await failure(503, { success: false, error: 'Back at noon.', code: 'maintenance_mode' })
    expect(err).toMatchObject({ status: 503, code: 'maintenance_mode', message: 'Back at noon.' })
    expect(handler).toHaveBeenCalledWith(expect.objectContaining({ kind: 'maintenance' }))

    handler.mockClear()
    const plain = await failure(503, { success: false, error: 'Upstream down.' })
    expect(plain.message).toBe('Upstream down.')
    expect(handler).not.toHaveBeenCalled()
  })

  it('a write always has a JSON body, and an answer without one reads as done', async () => {
    const bodies: unknown[] = []
    const adapter: AxiosAdapter = async (config) => {
      bodies.push(config.data)
      return { status: 204, statusText: '', data: '', headers: {}, config }
    }
    for (const send of [post, put]) expect(await send('/account', undefined, { adapter })).toMatchObject({ success: true })
    expect(await deleteRequest('/account', { adapter })).toMatchObject({ success: true })
    expect(bodies).toEqual(['{}', '{}', undefined])
  })

  it('a cancelled step-up surfaces the original 403 without a retry', async () => {
    const unregister = registerStepUpHandler(async () => { throw new Error('cancelled') })
    let calls = 0
    const adapter: AxiosAdapter = async (config) => {
      calls++
      throw new AxiosError('step up', 'ERR_BAD_RESPONSE', config, null, { status: 403, statusText: '', data: { success: false, error: 'Step-up required', code: 'step_up_required' }, headers: {}, config })
    }
    try {
      const err = await get<never>('/account/sessions', { adapter }).catch((e: unknown) => e as ApiError)
      expect(err).toMatchObject({ status: 403, code: 'step_up_required', message: 'Step-up required' })
      expect(calls).toBe(1)
    } finally {
      unregister()
    }
  })

  it.each([
    ['a timeout', new AxiosError('timeout of 1ms exceeded', 'ECONNABORTED', undefined, {}), { status: 408, code: 'TIMEOUT', message: 'The server took too long to answer. Please try again.' }],
    ['no response', new AxiosError('Network Error', 'ERR_NETWORK', undefined, {}), { status: 0, code: 'NETWORK_ERROR', message: 'We could not reach the server. Check your internet connection and try again.' }],
    ['a request that never left', new AxiosError(''), { status: 0, code: 'UNKNOWN_ERROR', message: 'Unknown error occurred' }],
  ])('%s becomes a typed ApiError', async (_name, thrown, expected) => {
    const err = await get<never>('/account', { adapter: async () => { throw thrown } }).catch((e: unknown) => e as ApiError)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject(expected)
  })
})
