import { describe, expect, it } from 'vitest'
import { flowNameCase } from './regex'

describe('flowNameCase (UIX-223)', () => {
  it('lower-cases and hyphenates what is typed, and removes nothing else', () => {
    expect(flowNameCase('Partner  Signup')).toBe('partner-signup')
    expect(flowNameCase('read:Users!')).toBe('read:users!')
  })
})
