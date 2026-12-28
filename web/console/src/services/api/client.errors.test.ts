import { afterEach, describe, expect, it, vi } from 'vitest'
import { AxiosError, type AxiosAdapter, type InternalAxiosRequestConfig } from 'axios'
import { ApiError, deleteRequest, get, patch, post, put } from './client'

/**
 * TST-022 case 12 (client.ts at 90 %): how the control-plane client turns a
 * failed request into the ApiError a page shows, for the shapes the other client
 * tests do not reach.
 */
function failWith(status: number, data: unknown, headers: Record<string, string> = {}): AxiosAdapter {
  return async (config: InternalAxiosRequestConfig) => {
    throw new AxiosError('failed', 'ERR_BAD_RESPONSE', config, null, { status, statusText: '', data, headers, config })
  }
}

const failure = (adapter: AxiosAdapter) => get<never>('/users', { adapter }).catch((err: unknown) => err as ApiError)

describe('control-plane client errors', () => {
  afterEach(() => vi.useRealTimers())

  it.each([
    [400, 'The request was invalid. Please check your input and try again.'],
    [403, 'You do not have permission to perform this action.'],
    [404, 'The requested resource could not be found.'],
    [409, 'This action conflicts with the current state. Please refresh and try again.'],
    [413, 'The request is too large. The limit is 1 MiB.'],
    [422, 'Some of the information provided was invalid. Please review and try again.'],
    [429, 'Too many requests. Please wait a moment and try again.'],
    [418, 'Something went wrong. Please try again.'],
    [502, 'The server ran into a problem. Please try again in a moment.'],
  ])('a %i with no message reads as its status sentence', async (status, sentence) => {
    const err = await failure(failWith(status, { success: false, error: '  ' }))
    expect(err).toBeInstanceOf(ApiError)
    expect(err.status).toBe(status)
    expect(err.message).toBe(sentence)
    expect(err.serverMessage).toBeUndefined()
  })

  it('a 429 with an HTTP-date Retry-After counts down to it; a past or unreadable one does not', async () => {
    vi.useFakeTimers({ now: new Date('2026-12-06T10:00:00Z'), toFake: ['Date'] })
    const dated = await failure(failWith(429, {}, { 'retry-after': 'Sun, 06 Dec 2026 10:00:45 GMT' }))
    expect(dated.retryAfter).toBe(45)
    expect(dated.message).toBe('Too many requests. Please try again in 45 seconds.')

    const past = await failure(failWith(429, {}, { 'retry-after': 'Sun, 06 Dec 2026 09:00:00 GMT' }))
    expect(past.retryAfter).toBe(0)
    expect(past.message).toBe('Too many requests. Please wait a moment and try again.')

    const unreadable = await failure(failWith(429, {}, { 'retry-after': 'later' }))
    expect(unreadable.retryAfter).toBeUndefined()
  })

  it('the server sentence wins over the status sentence, and a 429 keeps it', async () => {
    const err = await failure(failWith(429, { success: false, error: 'Slow down.' }, { 'retry-after': '5' }))
    expect(err).toMatchObject({ message: 'Slow down.', serverMessage: 'Slow down.', retryAfter: 5 })
  })

  it.each([
    ['a timeout', new AxiosError('timeout of 1ms exceeded', 'ECONNABORTED', undefined, {}), { status: 408, code: 'TIMEOUT', message: 'The server took too long to answer. Please try again.' }],
    ['no response', new AxiosError('Network Error', 'ERR_NETWORK', undefined, {}), { status: 0, code: 'NETWORK_ERROR', message: 'We could not reach the server. Check your internet connection and try again.' }],
    ['a request that never left', new AxiosError(''), { status: 0, code: 'UNKNOWN_ERROR', message: 'Unknown error occurred' }],
  ])('%s becomes a typed ApiError', async (_name, thrown, expected) => {
    const err = await failure(async () => { throw thrown })
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject(expected)
  })

  it('an empty 204 body reads as success for every method, and PATCH sends a JSON body', async () => {
    const seen: InternalAxiosRequestConfig[] = []
    const adapter: AxiosAdapter = async (config) => {
      seen.push(config)
      return { data: '', status: 204, statusText: 'No Content', headers: {}, config }
    }
    const ok = { success: true, message: 'Request completed successfully' }
    await expect(get('/x', { adapter })).resolves.toEqual(ok)
    await expect(post('/x', undefined, { adapter })).resolves.toEqual(ok)
    await expect(put('/x', undefined, { adapter })).resolves.toEqual(ok)
    await expect(patch('/x', undefined, { adapter })).resolves.toEqual(ok)
    await expect(deleteRequest('/x', { adapter })).resolves.toEqual(ok)
    expect(seen[3].method).toBe('patch')
    expect(seen[3].data).toBe('{}')
  })
})
