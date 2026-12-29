import { useMemo, useState, type ReactNode } from "react"
import { useParams, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Code, ScrollText } from "lucide-react"
import { Button, Card, CardContent, InitialsAvatar } from "@maintainerd/maintainerd-ui"
import { DetailHead, DetailLayout } from "@/components/details"
import { OutcomeBadge } from "@/components/badges"
import { useAuditLogEntry } from "@/hooks/useAuditLog"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"
import type { AuditLogEntry } from "@/services/api/audit-log/types"
import { auditActionName } from "../actionName"
import { formatAuditActor } from "../formatActor"
import { formatChangesJson } from "../formatChanges"
import { ChangesTable } from "../ChangesTable"
import { changedName, readChanges } from "../readChanges"

/** Who changed what: the change first, the technical record below it (UIX-385). */
export default function AuditLogDetailsPage() {
  const { t } = useTranslation()
  const { uuid } = useParams<{ uuid: string }>()
  const navigate = useNavigate()
  const [showsRaw, setShowsRaw] = useState(false)

  const { data: entry, isLoading, isError, error } = useAuditLogEntry(uuid || "")
  const actor = entry ? formatAuditActor(entry) : null
  const changes = useMemo(() => readChanges(entry?.changes), [entry?.changes])
  const name = useMemo(() => changedName(entry?.changes), [entry?.changes])

  return (
    <DetailLayout
      backLabel={t("auditLog.details.backLabel")}
      onBack={() => navigate(`/monitoring?tab=audit`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !entry}
      notFoundTitle={t("auditLog.details.notFoundTitle")}
      notFoundDescription={t("auditLog.details.notFoundDescription")}
    >
      {entry && actor && (
        <>
          <DetailHead icon={ScrollText} title={auditActionName(entry)} badge={<OutcomeBadge value={entry.outcome} />} />

          <Card className="gap-0 overflow-hidden py-0">
            <div className="flex items-center gap-3.5 px-6 py-5">
              <InitialsAvatar name={actor.label} className="size-10 text-sm" />
              <div className="min-w-0">
                <p className="text-base font-semibold [overflow-wrap:anywhere]">
                  {actor.label}
                  <span className="font-normal"> {whatHappened(entry)}</span>
                  {name && <> {name}</>}
                </p>
                <p className="text-sm text-muted-foreground">
                  {entry.ip_address
                    ? t("auditLog.details.whenAndWhere", { date: formatDateTime(entry.created_at, "dateTimeSeconds"), ip: entry.ip_address })
                    : formatDateTime(entry.created_at, "dateTimeSeconds")}
                </p>
              </div>
            </div>
            {changes && (changes.fields.length > 0 || changes.emptyCount > 0) && <ChangesTable {...changes} />}
          </Card>

          <Card>
            <CardContent>
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div>
                  <h2 className="text-base font-semibold">{t("auditLog.details.technical")}</h2>
                  <p className="text-sm text-muted-foreground">{t("auditLog.details.technicalDescription")}</p>
                </div>
                {Boolean(entry.changes) && (
                  <Button variant="outline" size="sm" className="h-9 gap-2" aria-expanded={showsRaw} onClick={() => setShowsRaw(!showsRaw)}>
                    <Code className="size-4" />
                    {showsRaw ? t("auditLog.details.hideRaw") : t("auditLog.details.showRaw")}
                  </Button>
                )}
              </div>
              <dl className="mt-4.5 grid gap-x-5 gap-y-4 sm:grid-cols-2">
                <Technical label={t("auditLog.details.action")} value={entry.action} />
                <Technical label={t("auditLog.details.resourceType")} value={entry.resource_type} />
                <Technical label={t("auditLog.details.resourceId")} value={entry.resource_id || EMPTY_VALUE} />
                <Technical label={t("auditLog.details.entryId")} value={entry.uuid} />
              </dl>
              {showsRaw && (
                <pre className="mt-5 overflow-auto rounded-md bg-muted p-3 text-xs">{formatChangesJson(entry.changes)}</pre>
              )}
            </CardContent>
          </Card>
        </>
      )}
    </DetailLayout>
  )
}

/** The action as the rest of a sentence: "Alex saved a profile". */
function whatHappened(entry: AuditLogEntry): string {
  const text = auditActionName(entry)
  return text.charAt(0).toLowerCase() + text.slice(1)
}

function Technical({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-[12.5px] text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 font-mono text-[12.5px] [overflow-wrap:anywhere]">{value}</dd>
    </div>
  )
}
