/** Every leaf message of a (possibly nested) details object, with the key path that leads to it. */
export function flattenDetails(details: object, path: string[] = []): { path: string[]; message: string }[] {
  return Object.entries(details).flatMap(([key, value]) => {
    const next = [...path, key]
    if (value && typeof value === 'object') return flattenDetails(value, next)
    return [{ path: next, message: String(value) }]
  })
}
