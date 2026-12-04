import { describe, expect, it } from 'vitest'
import { describeFieldErrors } from './useToast'

describe('describeFieldErrors (UIX-004)', () => {
  it('labels field errors for a person, never by raw backend key', () => {
    const text = describeFieldErrors({ display_name: 'cannot be blank', redirect_uris: { 0: 'must be a valid URL' } })
    expect(text).toBe('Display name cannot be blank; Redirect uris must be a valid URL')
    expect(text).not.toMatch(/display_name|redirect_uris/)
  })
})
