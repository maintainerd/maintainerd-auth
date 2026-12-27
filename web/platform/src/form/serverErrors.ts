import type { FieldValues, Path, UseFormSetError } from "react-hook-form"
import { fieldWords } from "./fieldWords"

/** A failure read into copy and, for a 422, per-field messages (useToast's parseError). */
export interface ParsedError {
  message: string
  fieldErrors?: Record<string, string>
  isValidationError: boolean
  /** The server answered 409: a value the person typed already exists (UIX-224). */
  isConflict?: boolean
}

/** A message keyword, the field it belongs to, and optional replacement copy. */
export type ServerErrorHint<T extends FieldValues> = readonly [keyword: string, field: Path<T>, override?: string]

/**
 * Puts a rejected submit's errors on the offending fields (UIX-004, UIX-016, UIX-104, UIX-113).
 * Structured validation `details` go through `fieldMap` (backend key → form
 * field). When none of them lands, the first hint whose keyword appears in the
 * message (lower-cased) takes it, so a bare "name already exists" still marks
 * the field. Order hints most specific first. A 409 that names no field (the
 * message carries the typed value, not the field name) goes to `conflictField`
 * when the form has one. Returns whether a field was set;
 * the caller still shows the toast for anything the form cannot place.
 */
export function applyServerErrors<T extends FieldValues>(
  parsed: ParsedError,
  setError: UseFormSetError<T>,
  fieldMap: Partial<Record<string, Path<T>>>,
  hints: readonly ServerErrorHint<T>[] = [],
  conflictField?: Path<T>,
): boolean {
  let mapped = false
  for (const [key, message] of Object.entries(parsed.fieldErrors ?? {})) {
    const field = fieldMap[key]
    if (field && message) {
      // Focus the first one, so a keyboard user lands on what to fix (UIX-017).
      setError(field, { type: "server", message }, { shouldFocus: !mapped })
      mapped = true
    }
  }
  if (mapped) return true
  // Without the typed name: "an API named billing-service already exists" is about
  // the name, not the service.
  const lower = parsed.message.toLowerCase().replace(/ named .* already exists/, " name already exists")
  // The key may have been spelled out for the reader already ("Body html must…").
  const hit = hints.find(([keyword]) => [keyword, fieldWords(keyword)].some((word) => lower.includes(word.toLowerCase())))
  if (!hit) {
    if (!parsed.isConflict || !conflictField) return false
    setError(conflictField, { type: "server", message: parsed.message }, { shouldFocus: true })
    return true
  }
  setError(hit[1], { type: "server", message: hit[2] ?? parsed.message }, { shouldFocus: true })
  return true
}

/** Hints that match each backend key and each form field name, in map order. */
export function hintsFromFieldMap<T extends FieldValues>(fieldMap: Partial<Record<string, Path<T>>>): ServerErrorHint<T>[] {
  return Object.entries(fieldMap).flatMap(([key, field]) => (field ? [[key, field] as const, [field, field] as const] : []))
}
