import i18n from "@/i18n"
import type { AuditLogEntry } from "@/services/api/audit-log/types"

/** Text of a key that is built from data, or undefined when the catalog has none. */
function lookup(key: string, values?: Record<string, string>): string | undefined {
  return i18n.exists(key) ? String(i18n.t(key as never, values as never)) : undefined
}

/** "add_apis" reads "Add apis": what is left when the catalog does not know a name yet. */
export function humanize(name: string): string {
  const words = name.replace(/[._]+/g, " ").trim()
  return words.charAt(0).toUpperCase() + words.slice(1)
}

/**
 * An audit action in plain words (UIX-379): `user.create` reads "Created a
 * user", and "Tried to create a user" when it did not happen. The technical
 * name stays beside it on the screen, for searching and for support.
 */
export function auditActionName({ action, resource_type: resource, outcome }: Pick<AuditLogEntry, "action" | "resource_type" | "outcome">): string {
  const dot = action.indexOf(".")
  const area = dot > 0 ? action.slice(0, dot) : resource
  const verb = dot > 0 ? action.slice(dot + 1) : action
  const form = outcome === "failure" ? "base" : "done"
  const thing = lookup(`auditLog.names.things.${area}`)
  const text =
    lookup(`auditLog.names.actions.${area}__${verb}.${form}`) ??
    (thing && lookup(`auditLog.names.verbs.${verb}.${form}`, { thing }))
  if (!text) return humanize(action)
  return form === "base" ? i18n.t("auditLog.names.tried", { what: text }) : text
}
