import { useTranslation } from "react-i18next"
import { formatUserAgent } from "@maintainerd/auth-platform/lib/userAgent"
import { OutcomeBadge } from "@/components/badges"
import { EntryPanel } from "@/components/details/EntryPanel"
import type { DetailFact } from "@/components/details"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"
import type { AuthEvent, AuthEventPerson } from "@/services/api/auth-events/types"
import { authEventName } from "../eventName"

const person = ({ name, login }: AuthEventPerson) => (name === login ? name : `${name} (${login})`)

/** One sign-in event beside the list. */
export function AuthEventPanel({ event, onClose }: { event: AuthEvent; onClose: () => void }) {
  const { t } = useTranslation()
  const facts: DetailFact[] = [
    { label: t("logMonitoring.details.result"), value: <OutcomeBadge value={event.result} /> },
    { label: t("logMonitoring.details.severity"), value: <OutcomeBadge value={event.severity} /> },
  ]
  if (event.error_reason) facts.push({ label: t("logMonitoring.details.errorReason"), value: <span className="text-destructive">{event.error_reason}</span> })
  if (event.actor) facts.push({ label: t("logMonitoring.details.actor"), value: person(event.actor) })
  if (event.target) facts.push({ label: t("logMonitoring.details.target"), value: person(event.target) })
  facts.push({ label: t("logMonitoring.details.ipAddress"), value: <span className="font-mono text-[13px]">{event.ip_address || EMPTY_VALUE}</span> })
  if (event.user_agent) facts.push({
    label: t("logMonitoring.details.userAgent"),
    value: <>{formatUserAgent(event.user_agent)}<span className="block text-xs text-muted-foreground">{event.user_agent}</span></>,
  })
  facts.push(
    { label: t("logMonitoring.columns.event"), value: <span className="font-mono text-[13px]">{event.event_type}</span> },
    { label: t("logMonitoring.details.category"), value: event.category },
  )
  return (
    <EntryPanel
      open
      onClose={onClose}
      title={authEventName(event.event_type)}
      description={formatDateTime(event.created_at, "dateTimeSeconds")}
      href={`/logs/${event.auth_event_id}`}
      facts={facts}
    />
  )
}
