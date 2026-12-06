import { describe, expect, it } from 'vitest'
import { formatUserAgent } from './userAgent'

const CHROME_WIN = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36'

describe('formatUserAgent', () => {
  it.each([
    [CHROME_WIN, 'Chrome on Windows'],
    [`${CHROME_WIN} Edg/120.0`, 'Edge on Windows'],
    ['Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 Version/17.0 Safari/605.1.15', 'Safari on macOS'],
    ['Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) CriOS/120.0 Mobile Safari/604.1', 'Chrome on iOS'],
    ['Mozilla/5.0 (X11; Linux x86_64; rv:121.0) Gecko/20100101 Firefox/121.0', 'Firefox on Linux'],
    ['Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/120.0 Mobile Safari/537.36 OPR/80.0', 'Opera on Android'],
  ])('names the browser and OS of %s', (ua, expected) => {
    expect(formatUserAgent(ua)).toBe(expected)
  })

  it('names only the half it recognises', () => {
    expect(formatUserAgent('Firefox/121.0')).toBe('Firefox')
    expect(formatUserAgent('Something (Windows NT 10.0)')).toBe('Windows')
  })

  it('falls back to the raw string, trimmed to 40 characters', () => {
    expect(formatUserAgent('curl/8.4.0')).toBe('curl/8.4.0')
    expect(formatUserAgent('x'.repeat(50))).toBe(`${'x'.repeat(40)}…`)
  })

  it('says the device is unknown when there is no user agent', () => {
    expect(formatUserAgent(null)).toBe('Unknown device')
    expect(formatUserAgent('   ')).toBe('Unknown device')
  })
})
