import { useState, useCallback, useMemo } from "react"
import i18n from "@/i18n"

export interface MetadataField {
  id: string
  key: string
  value: string
  /** What the server holds for this row; unset for a row added here. */
  stored?: { key: string; text: string; raw: unknown }
}

// Monotonic id source — Date.now() alone can collide when two fields are
// added within the same millisecond, which would make updates hit both rows.
let fieldSeq = 0
const nextFieldId = () => `field-${++fieldSeq}`

export interface UseMetadataFieldsOptions {
  /** Keys owned by first-class form controls; using them as metadata is an error. */
  reservedKeys?: ReadonlySet<string>
  /** Error prefix shown before the offending reserved keys. */
  reservedKeysMessage?: string
}

const MAX_KEY_LENGTH = 50
const KEY_PATTERN = /^[A-Za-z0-9_.-]+$/
// Names every JavaScript object already has: libraries on the way to the server
// drop them, so they would vanish behind a "saved".
const UNSAFE_KEYS = new Set(["__proto__", "constructor", "prototype"])

/** A key or value in a message, not longer than a line. */
const short = (text: string) => (text.length > 40 ? `${text.slice(0, 40)}…` : text)

/** A stored value as it is shown and edited. */
const textOf = (raw: unknown) => (typeof raw === "string" ? raw : JSON.stringify(raw))

/**
 * The value to save. An untouched one goes back exactly as it came, and an
 * edited one keeps its kind: 5 changed to 6 stays a number, an address stays an
 * object. Through text alone every save turned them into strings (UIX-369).
 */
function valueOf(field: MetadataField): unknown {
  const { stored, value } = field
  if (stored && stored.text === value) return stored.raw
  const text = value.trim()
  if (stored && typeof stored.raw !== "string") {
    try {
      const parsed: unknown = JSON.parse(text)
      if (typeof parsed === typeof stored.raw) return parsed
    } catch {
      // No longer that kind of value: it is text now.
    }
  }
  return text
}

/** What is wrong with the keys, first problem first. */
function keyProblem(fields: MetadataField[], reservedKeys?: ReadonlySet<string>, reservedKeysMessage?: string): string {
  const keys = fields.map((field) => field.key.trim()).filter(Boolean)
  for (const field of fields) {
    const key = field.key.trim()
    // A key set through the API follows the API's rules, not this form's.
    if (!key || field.stored?.key === field.key) continue
    if (key.length > MAX_KEY_LENGTH) return i18n.t("components.hooks.metadata.keyTooLong", { key: short(key), max: MAX_KEY_LENGTH })
    if (!KEY_PATTERN.test(key)) return i18n.t("components.hooks.metadata.charset", { key: short(key) })
  }
  const list = (found: string[]) => [...new Set(found)].join(", ")
  const reserved = keys.filter((key) => UNSAFE_KEYS.has(key) || reservedKeys?.has(key.toLowerCase()))
  if (reserved.length > 0) {
    return i18n.t("components.hooks.metadata.reservedKeys", {
      label: reservedKeysMessage ?? i18n.t("components.hooks.metadata.reservedLabel"),
      keys: list(reserved),
    })
  }
  const duplicates = keys.filter((key, index) => keys.indexOf(key) !== index)
  return duplicates.length > 0 ? i18n.t("components.hooks.metadata.duplicateKeys", { keys: list(duplicates) }) : ""
}

/** A row with only one half filled in. It would be dropped behind a "saved". */
function unfinishedRow(fields: MetadataField[]): string {
  for (const field of fields) {
    const key = field.key.trim()
    const hasValue = field.value.trim() !== "" || field.stored?.text === field.value
    if (key && !hasValue) return i18n.t("components.hooks.metadata.valueMissing", { key })
    if (!key && field.value.trim()) return i18n.t("components.hooks.metadata.keyMissing", { value: short(field.value.trim()) })
  }
  return ""
}

export function useMetadataFields({ reservedKeys, reservedKeysMessage }: UseMetadataFieldsOptions = {}) {
  const [customFields, setCustomFields] = useState<MetadataField[]>([])
  const [isMetadataChanged, setChanged] = useState(false)

  const metadataError = useMemo(
    () => keyProblem(customFields, reservedKeys, reservedKeysMessage),
    [customFields, reservedKeys, reservedKeysMessage],
  )

  const change = useCallback((next: (fields: MetadataField[]) => MetadataField[]) => {
    setChanged(true)
    setCustomFields(next)
  }, [])

  const addCustomField = useCallback(() => {
    change((prev) => [...prev, { id: nextFieldId(), key: "", value: "" }])
  }, [change])

  const removeCustomField = useCallback((id: string) => {
    change((prev) => prev.filter((field) => field.id !== id))
  }, [change])

  const updateCustomField = useCallback((id: string, key: string, value: string) => {
    change((prev) => prev.map((field) => (field.id === id ? { ...field, key, value } : field)))
  }, [change])

  /** Checked on save, not while a new row is being typed. */
  const metadataSaveError = useCallback(() => metadataError || unfinishedRow(customFields), [metadataError, customFields])

  /** Every row, `{}` when there is none: that is how the last one is removed. */
  const buildPayload = useCallback(
    (): Record<string, unknown> =>
      Object.fromEntries(customFields.filter((field) => field.key.trim()).map((field) => [field.stored?.key === field.key ? field.key : field.key.trim(), valueOf(field)])),
    [customFields],
  )

  const resetFields = useCallback((metadata?: Record<string, unknown> | null) => {
    setCustomFields(
      Object.entries(metadata ?? {}).map(([key, raw], index) => {
        const text = textOf(raw)
        return { id: `metadata-${index}`, key, value: text, stored: { key, text, raw } }
      }),
    )
    setChanged(false)
  }, [])

  return {
    customFields,
    metadataError,
    metadataSaveError,
    isMetadataChanged,
    addCustomField,
    removeCustomField,
    updateCustomField,
    buildPayload,
    resetFields,
  }
}
