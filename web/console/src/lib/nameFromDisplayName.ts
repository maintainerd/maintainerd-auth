const MAX_LENGTH = 50

/** "Pinelog for iOS" reads `pinelog-for-ios`: the technical name proposed for a new thing. */
export function nameFromDisplayName(displayName: string): string {
  return displayName
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, MAX_LENGTH)
    .replace(/^-+|-+$/g, "")
}
