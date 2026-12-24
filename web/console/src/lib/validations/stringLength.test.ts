import { describe, expect, it } from 'vitest'
import * as yup from 'yup'
import { charCount, maxChars, minChars } from './stringLength'

const max = (n: number) => yup.string().test(maxChars(n, () => `max ${n}`))
const min = (n: number) => yup.string().test(minChars(n, () => `min ${n}`))

// One sample per kind of character, so the limit is the same whatever the script:
// ASCII (1 UTF-16 unit), an accented letter (1), an emoji (2 units, 1 code point)
// and a CJK extension B character (2 units, 1 code point).
const SAMPLES: [string, string][] = [
  ['ASCII', 'a'],
  ['accented letters', 'é'],
  ['emoji', '😀'],
  ['CJK extension characters', '𠀀'],
  ['a combining sequence’s base and mark', 'e\u0301'],
]

describe('charCount', () => {
  it('counts code points, not UTF-16 units', () => {
    expect(charCount('')).toBe(0)
    expect(charCount('abc')).toBe(3)
    expect(charCount('😀'.repeat(400))).toBe(400)
    expect('😀'.repeat(400).length).toBe(800)
    expect(charCount('𠀀a')).toBe(2)
  })
})

describe('maxChars', () => {
  it.each(SAMPLES)('accepts n and refuses n+1 characters of %s', async (_name, unit) => {
    const n = 10
    const per = charCount(unit)
    await expect(max(n * per).validate(unit.repeat(n))).resolves.toBeTruthy()
    await expect(max(n * per).validate(unit.repeat(n + 1))).rejects.toThrow('max ' + n * per)
  })

  it('lets 400 emoji through a limit of 500 (UIX-320), where yup.max(500) refuses them', async () => {
    const value = '😀'.repeat(400)
    await expect(max(500).validate(value)).resolves.toBe(value)
    await expect(yup.string().max(500).isValid(value)).resolves.toBe(false)
    await expect(max(500).validate('😀'.repeat(501))).rejects.toThrow('max 500')
  })

  it('passes an absent value', async () => {
    await expect(max(3).validate(undefined)).resolves.toBeUndefined()
    await expect(max(3).nullable().validate(null)).resolves.toBeNull()
  })

  it('reports the limit as a parameter of the message', async () => {
    const schema = yup.string().test(maxChars(2, ({ max }) => `at most ${max}`))
    await expect(schema.validate('abc')).rejects.toThrow('at most 2')
  })
})

describe('minChars', () => {
  it.each(SAMPLES)('refuses n-1 and accepts n characters of %s', async (_name, unit) => {
    const n = 10
    const per = charCount(unit)
    await expect(min(n * per).validate(unit.repeat(n - 1))).rejects.toThrow('min ' + n * per)
    await expect(min(n * per).validate(unit.repeat(n))).resolves.toBeTruthy()
  })

  it('counts one emoji as one character, not two', async () => {
    await expect(min(2).validate('😀')).rejects.toThrow('min 2')
    await expect(min(2).validate('😀😀')).resolves.toBeTruthy()
  })

  it('passes an absent value', async () => {
    await expect(min(3).validate(undefined)).resolves.toBeUndefined()
  })
})
