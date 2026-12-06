import { describe, expect, it } from 'vitest'
import i18n from '@/i18n'
import { isRateLimitError, rateLimitMessage } from './rateLimit'

describe('isRateLimitError', () => {
  it('is a 429, or a 403 whose wording says too many attempts', () => {
    expect(isRateLimitError({ status: 429 })).toBe(true)
    expect(isRateLimitError(Object.assign(new Error('too many recovery attempts; try again later'), { status: 403 }))).toBe(true)
    expect(isRateLimitError({ status: 403, responseData: { error: 'Too many requests' } })).toBe(true)
  })

  it('keeps a real permission denial and other failures', () => {
    expect(isRateLimitError(Object.assign(new Error('forbidden'), { status: 403 }))).toBe(false)
    expect(isRateLimitError({ status: 403 })).toBe(false)
    expect(isRateLimitError({ status: 500 })).toBe(false)
    expect(isRateLimitError(null)).toBe(false)
  })
})

describe('rateLimitMessage', () => {
  it('states the wait when the server sent one, otherwise that nothing was lost', () => {
    expect(rateLimitMessage({ retryAfter: 30 })).toBe(i18n.t('errors.api.tooManyAttemptsRetry', { seconds: 30 }))
    expect(rateLimitMessage({ retryAfter: 0 })).toBe(i18n.t('components.rateLimit.nothingChanged'))
    expect(rateLimitMessage(null)).toBe(i18n.t('components.rateLimit.nothingChanged'))
  })
})
