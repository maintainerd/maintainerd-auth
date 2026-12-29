/** What a permission name says: "client:api:read" is reading the APIs of a client. */
interface ParsedPermission<T> {
  permission: T
  action: string
  /** Only for one's own account, such as "account:profile:read:self". */
  own: boolean
}

export interface PermissionGroup<T> {
  /** The words before the action, such as "client:api". */
  resource: string
  title: string
  own: boolean
  items: ParsedPermission<T>[]
}

const WORDS: Record<string, string> = {
  api: "API", ip: "IP", mfa: "MFA", sms: "SMS", uri: "URI", idp: "identity provider", client: "application",
}

/** "ip-restriction-rule" as a person writes it: "IP restriction rule". */
export function readableName(name: string): string {
  const text = name.split(/[:_-]+/).filter(Boolean).map((word) => WORDS[word] ?? word).join(" ")
  return text.charAt(0).toUpperCase() + text.slice(1)
}

/** Puts permissions about the same thing together, by name. */
export function groupPermissions<T extends { name: string }>(permissions: readonly T[]): PermissionGroup<T>[] {
  const groups = new Map<string, PermissionGroup<T>>()
  for (const permission of permissions) {
    const parts = permission.name.split(":")
    const own = parts.length > 2 && parts[parts.length - 1] === "self"
    if (own) parts.pop()
    const action = parts.length > 1 ? parts[parts.length - 1] : ""
    const resource = (parts.length > 1 ? parts.slice(0, -1) : parts).join(":")
    const key = own ? `${resource}:self` : resource
    const group = groups.get(key) ?? { resource: key, title: readableName(resource), own, items: [] }
    group.items.push({ permission, action, own })
    groups.set(key, group)
  }
  return [...groups.values()].sort((a, b) => a.title.localeCompare(b.title))
}
