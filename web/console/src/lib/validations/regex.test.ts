import { describe, expect, it } from 'vitest'
import { sanitizeClientName, sanitizeName, sanitizeSlug } from './regex'

describe('slug sanitizers (UIX-223)', () => {
  it('lower-cases capital letters instead of deleting them', () => {
    expect(sanitizeSlug('read:Users')).toBe('read:users')
    expect(sanitizeName('Qa-App')).toBe('qa-app')
    expect(sanitizeClientName('Qa-App_One')).toBe('qa-app_one')
  })

  it('still strips spaces and symbols', () => {
    expect(sanitizeSlug('a b!c:d')).toBe('abc:d')
    expect(sanitizeName('a:b c')).toBe('abc')
    expect(sanitizeClientName('a b.c_d')).toBe('abc_d')
  })
})
