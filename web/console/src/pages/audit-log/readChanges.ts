import { readableName } from "@/lib/permissionGroups"
import { isPlainObject, parseJsonStrings } from "./formatChanges"

export interface FieldChange {
  key: string
  label: string
  before: unknown
  after: unknown
  isSame: boolean
}

/** Times and ids the server sets itself: they say nothing about what was done. The raw record has them. */
const BOOKKEEPING = /^(created|updated)_?at$|(^|_|[a-z])uuid$/i

/** A value the server keeps as a code, such as `prefer_not_to_say`, in words. A name stays as it was typed. */
const CODE = /^[a-z]+(_[a-z]+)+$/
const TYPED = /name|identifier|key|scope|subject|value/i
export const readableValue = (key: string, value: string): string => (CODE.test(value) && !TYPED.test(key) ? readableName(value) : value)

/** What the changed thing is called, when its record says so. */
export function changedName(changes: unknown): string | null {
  const parsed = parseJsonStrings(changes)
  if (!isPlainObject(parsed)) return null
  for (const side of [parsed.after, parsed.before]) {
    if (!isPlainObject(side)) continue
    const byName = new Map(Object.entries(side).map(([key, value]) => [key.toLowerCase().replaceAll("_", ""), value]))
    for (const key of ["displayname", "name", "username", "email", "subject"]) {
      const value = byName.get(key)
      if (typeof value === "string" && value.trim()) return value
    }
  }
  return null
}

export const isEmpty = (value: unknown): boolean =>
  value === null || value === undefined || value === ""
  || (Array.isArray(value) && value.length === 0)
  || (isPlainObject(value) && Object.keys(value).length === 0)

/**
 * The fields of an entry with what they were and what they became (UIX-385).
 * Null for an entry that did not record it that way; it still has its raw record.
 */
export function readChanges(changes: unknown): { fields: FieldChange[]; emptyCount: number } | null {
  const parsed = parseJsonStrings(changes)
  if (!isPlainObject(parsed)) return null
  const before = isPlainObject(parsed.before) ? parsed.before : null
  const after = isPlainObject(parsed.after) ? parsed.after : null
  if (!before && !after) return null

  const keys = [...new Set([...Object.keys(before ?? {}), ...Object.keys(after ?? {})])].filter((key) => !BOOKKEEPING.test(key))
  const all = keys.map((key) => ({
    key,
    label: readableName(key.replace(/([a-z\d])([A-Z])/g, "$1_$2").toLowerCase()),
    before: before?.[key],
    after: after?.[key],
    isSame: JSON.stringify(before?.[key] ?? null) === JSON.stringify(after?.[key] ?? null),
  }))
  const fields = all
    .filter((field) => !(isEmpty(field.before) && isEmpty(field.after)))
    .sort((a, b) => a.label.localeCompare(b.label))
  // What changed comes first.
  return { fields: [...fields.filter((f) => !f.isSame), ...fields.filter((f) => f.isSame)], emptyCount: all.length - fields.length }
}
