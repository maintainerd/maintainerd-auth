import { Link, useParams, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { FileText, LogIn } from "lucide-react"
import { OutcomeBadge } from "@/components/badges"
import { authEventName } from "../eventName"
import { DetailLayout, type DetailFact } from "@/components/details"
import { DetailHead } from "@/components/details"
import { InformationCard } from "@/components/card/InformationCard"
import { useAuthEvent } from "@/hooks/useAuthEvents"
import { formatDateTime } from "@/lib/format"
import type { AuthEventPerson } from "@/services/api/auth-events/types"

function InfoRow({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1 sm:flex-row sm:items-baseline sm:gap-4">
      <dt className="w-44 shrink-0 text-xs font-medium text-muted-foreground">
        {label}
      </dt>
      <dd className="min-w-0 text-sm">{value}</dd>
    </div>
  )
}

function PersonLink({ person }: { person: AuthEventPerson }) {
  return (
    <span className="flex flex-wrap items-baseline gap-x-2">
      <Link to={`/users/${person.user_id}`} className="underline underline-offset-4">{person.name}</Link>
      {person.login !== person.name && <span className="break-all text-muted-foreground">{person.login}</span>}
    </span>
  )
}

export default function AuthEventDetailsPage() {
  const { t } = useTranslation()
  const { eventId } = useParams<{ eventId: string }>()
  const navigate = useNavigate()

  const { data: event, isLoading, isError, error } = useAuthEvent(eventId || "")

  const attributes: DetailFact[] = [
    { label: t("logMonitoring.details.category"), value: event?.category ?? "" },
    { label: t("logMonitoring.details.severity"), value: event?.severity ?? "" },
    { label: t("logMonitoring.details.result"), value: event?.result ?? "" },
    { label: t("logMonitoring.details.ipAddress"), value: event?.ip_address ?? "" },
    { label: t("logMonitoring.details.timestamp"), value: event ? formatDateTime(event.created_at, "dateTimeSeconds") : "" },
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
          <DetailHead
            icon={LogIn}
            title={authEventName(event.event_type)}
            badge={<OutcomeBadge value={event.result} />}
            subtitle={<><span className="font-mono text-xs">{event.event_type}</span>{event.description && ` · ${event.description}`}</>}
            attributes={attributes}
          />

          <InformationCard
            title={t("logMonitoring.details.card.title")}
            icon={FileText}
            description={t("logMonitoring.details.card.description")}
          >
            <dl className="space-y-4">
              {event.actor && <InfoRow label={t("logMonitoring.details.actor")} value={<PersonLink person={event.actor} />} />}
              {event.target && <InfoRow label={t("logMonitoring.details.target")} value={<PersonLink person={event.target} />} />}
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
