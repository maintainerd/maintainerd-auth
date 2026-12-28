/**
 * The one way both apps render dates, times and numbers (UIX-018, UIX-117):
 * `Intl`, in the locale the message layer resolved, so a page never mixes a fixed English pattern with the browser's.
 */
import i18n from 'i18next'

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

/*
 * Boundary conversions between an <input type="datetime-local"> value and the
 * RFC3339 timestamps the API speaks.
 *
 * The two formats are not interchangeable: a datetime-local value is
 * "2026-08-05T14:30" — no seconds, no UTC offset — and the API parses schedule
 * fields with Go's time.RFC3339, rejecting both that shape and an empty string
 * (internal/tenant/validation_setting.go, optionalRFC3339Time). Submitting the
 * raw input value is therefore a guaranteed 422.
 */

/** Pad a date part to the two digits a datetime-local value requires. */
function pad(value: number): string {
  return String(value).padStart(2, "0")
}

/**
 * Converts a datetime-local input value into an RFC3339 timestamp, or null when
 * the field is empty.
 *
 * An offset-less date-time string is parsed as local time by JS, and
 * toISOString() renders it back as UTC, so the instant the user picked survives
 * the conversion regardless of the browser's timezone. Empty and unparseable
 * values become null rather than "": the API accepts JSON null as "nothing
 * scheduled" but 422s on an empty string.
 */
export function toRfc3339(value: string | null | undefined): string | null {
  if (value === null || value === undefined || value.trim() === "") return null
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return null
  return parsed.toISOString()
}

/**
 * Converts an RFC3339 timestamp from the API into the "YYYY-MM-DDTHH:mm" shape a
 * datetime-local input accepts, or null when nothing is scheduled.
 *
 * The parts are read with the local getters (not toISOString) so the wall clock
 * shown to the user is their own — rendering the UTC instant instead would shift
 * the visible time by the timezone offset and silently reschedule the window on
 * the next save.
 */
export function toDatetimeLocalInput(value: string | null | undefined): string | null {
  if (value === null || value === undefined || value.trim() === "") return null
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return null
  return (
    `${parsed.getFullYear()}-${pad(parsed.getMonth() + 1)}-${pad(parsed.getDate())}` +
    `T${pad(parsed.getHours())}:${pad(parsed.getMinutes())}`
  )
}

/**
 * A waiting time in the unit a person thinks in, rounded up: "45 seconds",
 * "30 minutes", "3 hours". A lockout read "1,799 seconds" (UIX-355).
 */
export function formatWait(seconds: number, options: Pick<FormatOptions, 'locale'> = {}): string {
  const [size, unit] = seconds <= 90 ? [1, 'second'] : seconds <= 7200 ? [60, 'minute'] : [3600, 'hour']
  const locale = currentLocale(options.locale)
  return memo(numberFormats, `${locale}|wait|${unit}`, () =>
    new Intl.NumberFormat(locale, { style: 'unit', unit: unit as string, unitDisplay: 'long' })).format(Math.ceil(seconds / (size as number)))
}
