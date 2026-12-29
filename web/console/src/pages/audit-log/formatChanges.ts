/** The changes of an audit entry as readable JSON; JSON inside a string is opened up too. */
export function formatChangesJson(changes: unknown): string {
  const parsed = parseJsonStrings(changes)
  const formatted = JSON.stringify(parsed, null, 2)
  return formatted ?? String(parsed)
}

export function parseJsonStrings(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(parseJsonStrings)

  if (isPlainObject(value)) {
    return Object.fromEntries(
      Object.entries(value).map(([key, nestedValue]) => [key, parseJsonStrings(nestedValue)]),
    )
  }

  if (typeof value !== "string") return value

  const trimmed = value.trim()
  if (!trimmed || !["{", "["].includes(trimmed[0])) return value

  try {
    return parseJsonStrings(JSON.parse(trimmed))
  } catch {
    return value
  }
}

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
}
