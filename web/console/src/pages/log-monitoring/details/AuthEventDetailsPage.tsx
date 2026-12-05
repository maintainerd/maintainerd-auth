import { useParams, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { ShieldCheck, ShieldAlert, MapPin, Clock, Activity, FileText } from "lucide-react"
import { DetailLayout, StatusBadge, type DetailAttribute } from "@/components/details"
import { DetailHeaderCard } from "@/components/details"
import { InformationCard } from "@/components/card/InformationCard"
import { useAuthEvent } from "@/hooks/useAuthEvents"
import { formatDateTime } from "@/lib/format"

function InfoRow({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1 sm:flex-row sm:items-baseline sm:gap-4">
      <dt className="w-44 shrink-0 text-xs font-medium uppercase tracking-wide text-muted-foreground">
        {label}
      </dt>
      <dd className="min-w-0 text-sm">{value}</dd>
    </div>
  )
}

export default function AuthEventDetailsPage() {
  const { t } = useTranslation()
  const { eventId } = useParams<{ eventId: string }>()
  const navigate = useNavigate()

  const { data: event, isLoading, isError, error } = useAuthEvent(eventId || "")

  const attributes: DetailAttribute[] = [
    { icon: Activity, label: t("logMonitoring.details.category"), value: event?.category ?? "" },
    { icon: event?.severity === "CRITICAL" ? ShieldAlert : ShieldCheck, label: t("logMonitoring.details.severity"), value: event?.severity ?? "" },
    { icon: ShieldCheck, label: t("logMonitoring.details.result"), value: event?.result ?? "" },
    { icon: MapPin, label: t("logMonitoring.details.ipAddress"), value: event?.ip_address ?? "" },
    { icon: Clock, label: t("logMonitoring.details.timestamp"), value: event ? formatDateTime(event.created_at, "dateTimeSeconds") : "" },
  ]

  return (
    <DetailLayout
      backLabel={t("logMonitoring.details.backLabel")}
      onBack={() => navigate(`/monitoring?tab=logs`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !event}
      notFoundTitle={t("logMonitoring.details.notFoundTitle")}
      notFoundDescription={t("logMonitoring.details.notFoundDescription")}
    >
      {event && (
        <>
          <DetailHeaderCard
            title={event.event_type}
            badge={<StatusBadge status={event.result === "success" ? "active" : "inactive"} />}
            subtitle={event.description ?? undefined}
            attributes={attributes}
          />

          <InformationCard
            title={t("logMonitoring.details.card.title")}
            icon={FileText}
            description={t("logMonitoring.details.card.description")}
          >
            <dl className="space-y-4">
              <InfoRow label={t("logMonitoring.details.eventId")} value={<span className="font-mono text-xs break-all">{event.auth_event_id}</span>} />
              {event.error_reason && (
                <InfoRow
                  label={t("logMonitoring.details.errorReason")}
                  value={<span className="text-destructive">{event.error_reason}</span>}
                />
              )}
              {event.user_agent && (
                <InfoRow label={t("logMonitoring.details.userAgent")} value={<span className="break-all text-xs">{event.user_agent}</span>} />
              )}
              {event.trace_id && (
                <InfoRow label={t("logMonitoring.details.traceId")} value={<code className="text-xs">{event.trace_id}</code>} />
              )}
              {event.metadata && Object.keys(event.metadata).length > 0 && (
                <InfoRow
                  label={t("logMonitoring.details.metadata")}
                  value={
                    <pre className="max-h-48 overflow-auto rounded bg-muted p-2 text-xs">
                      {JSON.stringify(event.metadata, null, 2)}
                    </pre>
                  }
                />
              )}
            </dl>
          </InformationCard>
        </>
      )}
    </DetailLayout>
  )
}
