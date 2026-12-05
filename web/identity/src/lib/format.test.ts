import { afterEach, describe, expect, it } from 'vitest'
import i18n from '@/i18n'
import { EMPTY_VALUE, formatDateTime, formatNumber, formatRelative } from './format'

// One instant, read in UTC so the assertions do not depend on the machine's zone.
const AT = '2026-12-05T15:04:05Z'
const utc = { timeZone: 'UTC' }

describe('format (UIX-117): one Intl module, two locales', () => {
  afterEach(async () => {
    await i18n.changeLanguage('en-US')
  })

  it('formats dates with each preset in en-US', () => {
    expect(formatDateTime(AT, 'date', utc)).toBe('Dec 5, 2026')
    expect(formatDateTime(AT, 'dateLong', utc)).toBe('December 5, 2026')
    expect(formatDateTime(AT, 'dateNumeric', utc)).toBe('12/5/2026')
    expect(formatDateTime(AT, 'dateTime', utc)).toBe('Dec 5, 2026, 3:04 PM')
    expect(formatDateTime(AT, 'dateTimeSeconds', utc)).toBe('Dec 5, 2026, 3:04:05 PM')
    expect(formatDateTime(AT, 'dateTimeLong', utc)).toBe('December 5, 2026 at 3:04 PM')
    expect(formatDateTime(AT, 'dateTimeNumeric', utc)).toBe('12/5/2026, 3:04:05 PM')
    expect(formatDateTime(AT, 'monthShort', utc)).toBe('Dec')
  })

  it('follows the active language: de-DE orders and punctuates its own way', async () => {
    await i18n.changeLanguage('de-DE')
    expect(formatDateTime(AT, 'date', utc)).toBe('05.12.2026')
    expect(formatDateTime(AT, 'dateLong', utc)).toBe('5. Dezember 2026')
    expect(formatDateTime(AT, 'dateTime', utc)).toBe('05.12.2026, 15:04')
    expect(formatNumber(1234567.5)).toBe('1.234.567,5')
    expect(formatRelative('2026-12-05T15:00:00Z', new Date(AT))).toBe('vor 4 Minuten')
  })

  it('keeps a date-only value on its calendar day with timeZone UTC', () => {
    expect(formatDateTime('1990-01-25', 'dateNumeric', utc)).toBe('1/25/1990')
  })

  it('shows an em dash for a missing or unparseable value instead of throwing', () => {
    expect(formatDateTime(null)).toBe(EMPTY_VALUE)
    expect(formatDateTime('')).toBe(EMPTY_VALUE)
    expect(formatDateTime('not a date')).toBe(EMPTY_VALUE)
    expect(formatRelative(undefined)).toBe(EMPTY_VALUE)
    expect(formatNumber(Number.NaN)).toBe(EMPTY_VALUE)
  })

  it('formats numbers with options', () => {
    expect(formatNumber(1234567)).toBe('1,234,567')
    expect(formatNumber(0.25, { style: 'percent' })).toBe('25%')
  })

  it('picks the largest whole unit for relative times, with words for near ones', () => {
    const now = new Date(AT)
    expect(formatRelative('2026-12-05T15:04:00Z', now)).toBe('5 seconds ago')
    expect(formatRelative('2026-12-05T13:04:05Z', now)).toBe('2 hours ago')
    expect(formatRelative('2026-12-04T15:04:05Z', now)).toBe('yesterday')
    expect(formatRelative('2026-12-08T15:04:05Z', now)).toBe('in 3 days')
    expect(formatRelative(AT, now)).toBe('now')
    expect(formatRelative('2024-12-05T15:04:05Z', now)).toBe('2 years ago')
  })
})
