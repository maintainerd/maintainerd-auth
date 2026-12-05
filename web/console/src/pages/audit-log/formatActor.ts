import i18n from "@/i18n"
import type { AuditLogEntry } from "@/services/api/audit-log/types"

export function formatAuditActor(entry: AuditLogEntry) {
  // Actors are identified by their resolved (denormalized) name only — internal
  // integer PKs are never sent to the client, so the presence of a name is the
  // user-vs-client-vs-system discriminator.
  if (entry.actor_user_name != null) {
    return { kind: "user" as const, label: entry.actor_user_name, context: i18n.t("auditLog.actor.user") }
  }

  if (entry.actor_client_name != null) {
    return { kind: "client" as const, label: entry.actor_client_name, context: i18n.t("auditLog.actor.client") }
  }

  return { kind: "system" as const, label: i18n.t("auditLog.actor.system"), context: i18n.t("auditLog.actor.noActor") }
}
