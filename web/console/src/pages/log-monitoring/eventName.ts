import i18n from "@/i18n"
import { humanize } from "@/pages/audit-log/actionName"

/** A sign-in event in plain words (UIX-379); the technical name stays beside it. */
export function authEventName(eventType: string): string {
  const key = `logMonitoring.names.${eventType.replace(/\./g, "_")}`
  return i18n.exists(key) ? String(i18n.t(key as never)) : humanize(eventType.replace(/^(authn|authz|sys|system)_/, ""))
}
