/**
 * The one way this app renders dates, times and numbers (UIX-117, the same
 * module as the console's UIX-018): `Intl`, in the locale the message layer
 * resolved, so a page never mixes a fixed English pattern with the browser's.
 */
import i18n from '@/i18n'

type DateInput = string | number | Date | null | undefined

const DATE_PRESETS = {
  /** Dec 5, 2026 */
  date: { dateStyle: 'medium' },
  /** December 5, 2026 */
  dateLong: { dateStyle: 'long' },
  /** 12/5/2026 */
  dateNumeric: {},
  /** Dec 5, 2026, 3:04 PM */
  dateTime: { dateStyle: 'medium', timeStyle: 'short' },
  /** Dec 5, 2026, 3:04:05 PM */
  dateTimeSeconds: { dateStyle: 'medium', timeStyle: 'medium' },
  /** December 5, 2026 at 3:04 PM */
  dateTimeLong: { dateStyle: 'long', timeStyle: 'short' },
  /** Dec (a month picker's label) */
  monthShort: { month: 'short' },
  /** 12/5/2026, 3:04:05 PM */
  dateTimeNumeric: { year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric' },
} satisfies Record<string, Intl.DateTimeFormatOptions>

export type DatePreset = keyof typeof DATE_PRESETS

/** Shown for a missing or unparseable value, so one bad timestamp cannot break a page. */
export const EMPTY_VALUE = '—'

interface FormatOptions {
  /** Defaults to the active language. */
  locale?: string
  /** `UTC` for a date-only value such as a birthdate, so it is not shifted a day west of Greenwich. */
  timeZone?: string
}

// Intl formatters are costly to build and every table row asks for one.
const dateFormats = new Map<string, Intl.DateTimeFormat>()
const relativeFormats = new Map<string, Intl.RelativeTimeFormat>()
const numberFormats = new Map<string, Intl.NumberFormat>()

function memo<T>(store: Map<string, T>, key: string, make: () => T): T {
  let value = store.get(key)
  if (value === undefined) {
    value = make()
    store.set(key, value)
  }
  return value
}

function currentLocale(locale?: string): string {
  return locale ?? i18n.language ?? 'en'
}

function toDate(value: DateInput): Date | null {
  if (value === null || value === undefined || value === '') return null
  const date = value instanceof Date ? value : new Date(value)
  return Number.isNaN(date.getTime()) ? null : date
}

export function formatDateTime(value: DateInput, preset: DatePreset = 'dateTime', options: FormatOptions = {}): string {
  const date = toDate(value)
  if (!date) return EMPTY_VALUE
  const locale = currentLocale(options.locale)
  return memo(dateFormats, `${locale}|${preset}|${options.timeZone ?? ''}`, () =>
    new Intl.DateTimeFormat(locale, { ...DATE_PRESETS[preset], timeZone: options.timeZone })).format(date)
}

const RELATIVE_UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 365 * 24 * 3600],
  ['month', 30 * 24 * 3600],
  ['week', 7 * 24 * 3600],
  ['day', 24 * 3600],
  ['hour', 3600],
  ['minute', 60],
  ['second', 1],
]

/** "3 minutes ago", "in 2 days", "yesterday": the largest whole unit between value and now. */
export function formatRelative(value: DateInput, now: Date = new Date(), options: Pick<FormatOptions, 'locale'> = {}): string {
  const date = toDate(value)
  if (!date) return EMPTY_VALUE
  const seconds = Math.round((date.getTime() - now.getTime()) / 1000)
  const [unit, size] = RELATIVE_UNITS.find(([, s]) => Math.abs(seconds) >= s) ?? RELATIVE_UNITS[RELATIVE_UNITS.length - 1]
  const locale = currentLocale(options.locale)
  return memo(relativeFormats, locale, () => new Intl.RelativeTimeFormat(locale, { numeric: 'auto' }))
    .format(Math.round(seconds / size), unit)
}

export function formatNumber(value: number | null | undefined, options: Intl.NumberFormatOptions & Pick<FormatOptions, 'locale'> = {}): string {
  if (value === null || value === undefined || Number.isNaN(value)) return EMPTY_VALUE
  const { locale: requested, ...numberOptions } = options
  const locale = currentLocale(requested)
  return memo(numberFormats, `${locale}|${JSON.stringify(numberOptions)}`, () => new Intl.NumberFormat(locale, numberOptions))
    .format(value)
}
