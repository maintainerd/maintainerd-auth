/**
 * UIX-104 / UIX-107: one error model. The interceptor reads both error shapes
 * into a typed code plus a human sentence, and a throttle or lockout never
 * navigates by itself.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AxiosError, type AxiosAdapter, type InternalAxiosRequestConfig } from 'axios'
import { ApiError, axiosInstance, get, setLimitRedirectHandler } from './client'
import { registerStepUpHandler } from './stepUp'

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
    expect(err.message).toBe('email is not verified')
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
    expect(handler).toHaveBeenCalledWith('tenant_unavailable')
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
})
