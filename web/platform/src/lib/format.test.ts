import { afterEach, describe, expect, it } from 'vitest'
import i18n from 'i18next'
import { EMPTY_VALUE, formatDateTime, formatNumber, formatRelative, formatWait, toDatetimeLocalInput, toRfc3339 } from './format'

// One instant, read in UTC so the assertions do not depend on the machine's zone.
const AT = '2026-12-05T15:04:05Z'
const utc = { timeZone: 'UTC' }

describe('format (UIX-018, UIX-117): one Intl module, two locales', () => {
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

// The shape Go's time.RFC3339 accepts. Kept here so a regression that emits a
// bare datetime-local value fails the assertion rather than the API.
const RFC3339 = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/

describe("toRfc3339", () => {
  it("converts a datetime-local value to an RFC3339 timestamp at the same instant", () => {
    const result = toRfc3339("2026-08-05T14:30")

    expect(result).toMatch(RFC3339)
    expect(new Date(result as string).getTime()).toBe(new Date(2026, 7, 5, 14, 30, 0, 0).getTime())
  })

  it("passes an already-RFC3339 value through without moving the instant", () => {
    const result = toRfc3339("2026-08-05T14:30:00Z")

    expect(result).toMatch(RFC3339)
    expect(new Date(result as string).getTime()).toBe(new Date("2026-08-05T14:30:00Z").getTime())
  })

  it.each([
    ["an empty string", ""],
    ["whitespace", "   "],
    ["null", null],
    ["undefined", undefined],
  ])("returns null for %s, because the API rejects an empty string but accepts null", (_label, value) => {
    expect(toRfc3339(value)).toBeNull()
  })

  it("returns null for an unparseable value instead of forwarding a 422", () => {
    expect(toRfc3339("not-a-date")).toBeNull()
  })
})

describe("toDatetimeLocalInput", () => {
  it("renders a stored timestamp as the local wall clock the input expects", () => {
    const stored = new Date(2026, 7, 5, 14, 30).toISOString()

    expect(toDatetimeLocalInput(stored)).toBe("2026-08-05T14:30")
  })

  it("zero-pads month, day, hour and minute so the input can parse the value", () => {
    const stored = new Date(2026, 0, 2, 3, 4).toISOString()

    expect(toDatetimeLocalInput(stored)).toBe("2026-01-02T03:04")
  })

  it.each([
    ["an empty string", ""],
    ["whitespace", "   "],
    ["null", null],
    ["undefined", undefined],
  ])("returns null for %s", (_label, value) => {
    expect(toDatetimeLocalInput(value)).toBeNull()
  })

  it("returns null for an unparseable value rather than showing 'Invalid Date'", () => {
    expect(toDatetimeLocalInput("not-a-date")).toBeNull()
  })
})

describe("round trip", () => {
  it("keeps the wall clock the user typed stable across a save", () => {
    const typed = "2026-08-05T14:30"

    expect(toDatetimeLocalInput(toRfc3339(typed))).toBe(typed)
  })

  it("keeps the instant stored by the API stable across a load and re-save", () => {
    const stored = "2026-08-05T14:30:00Z"

    const reSaved = toRfc3339(toDatetimeLocalInput(stored))

    expect(reSaved).toMatch(RFC3339)
    expect(new Date(reSaved as string).getTime()).toBe(new Date(stored).getTime())
  })

  it("keeps an offset timestamp's instant stable, whatever the local timezone is", () => {
    const stored = "2026-08-05T14:30:00+08:00"

    const reSaved = toRfc3339(toDatetimeLocalInput(stored))

    expect(new Date(reSaved as string).getTime()).toBe(new Date(stored).getTime())
  })

  it("maps a cleared field to null in both directions", () => {
    expect(toRfc3339(toDatetimeLocalInput(null))).toBeNull()
    expect(toDatetimeLocalInput(toRfc3339(""))).toBeNull()
  })
})

describe('formatWait (UIX-355)', () => {
  it.each([
    [1, '1 second'],
    [90, '90 seconds'],
    [91, '2 minutes'],
    [1799, '30 minutes'],
    [7200, '120 minutes'],
    [7201, '3 hours'],
  ])('%i seconds are %s', (seconds, text) => {
    expect(formatWait(seconds)).toBe(text)
  })

  it('speaks the asked language', () => {
    expect(formatWait(1799, { locale: 'de' })).toBe('30 Minuten')
  })
})
