import { useTranslation } from "react-i18next"
import { OutcomeBadge } from "@/components/badges"
import { EntryPanel } from "@/components/details/EntryPanel"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"
import type { AuditLogEntry } from "@/services/api/audit-log/types"
import { auditActionName } from "../actionName"
import { formatAuditActor } from "../formatActor"
import { formatChangesJson } from "../formatChanges"

/** One audit entry beside the list. */
export function AuditLogPanel({ entry, onClose }: { entry: AuditLogEntry; onClose: () => void }) {
  const { t } = useTranslation()
  const actor = formatAuditActor(entry)
  return (
    <EntryPanel
      open
      onClose={onClose}
      title={auditActionName(entry)}
      description={formatDateTime(entry.created_at, "dateTimeSeconds")}
      href={`/audit-log/${entry.uuid}`}
      facts={[
        { label: t("auditLog.details.outcome"), value: <OutcomeBadge value={entry.outcome} /> },
        { label: t("auditLog.details.actor"), value: actor.kind === "system" ? actor.label : `${actor.label}, ${actor.context}` },
        { label: t("auditLog.details.ipAddress"), value: <span className="font-mono text-[13px]">{entry.ip_address || EMPTY_VALUE}</span> },
        { label: t("auditLog.details.action"), value: <span className="font-mono text-[13px]">{entry.action}</span> },
        { label: t("auditLog.details.resourceType"), value: entry.resource_type },
        { label: t("auditLog.details.resourceId"), value: <span className="font-mono text-[13px]">{entry.resource_id || EMPTY_VALUE}</span> },
      ]}
    >
      {entry.changes && (
        <div>
          <p className="text-xs text-muted-foreground">{t("auditLog.details.changesCard")}</p>
          <pre className="mt-1 whitespace-pre-wrap rounded-md bg-muted p-3 text-xs [overflow-wrap:anywhere]">{formatChangesJson(entry.changes)}</pre>
        </div>
      )}
    </EntryPanel>
  )
}
