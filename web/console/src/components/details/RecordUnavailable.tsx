import { ArrowLeft, AlertCircle } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button, StatusMessage } from "@maintainerd/maintainerd-ui"
import { errorKind } from "@/services/api/errors"

interface RecordUnavailableProps {
  /** Why the record did not load. Without one, the record does not exist. */
  error?: unknown
  notFoundTitle?: string
  notFoundDescription?: string
  backLabel: string
  onBack: () => void
}

/**
 * The card a record page or an edit form shows in place of a record it could
 * not load. "Not found" is said only when the server said so: a refusal and an
 * outage have their own words, and an outage offers another try (UIX-371).
 */
export function RecordUnavailable({ error, notFoundTitle, notFoundDescription, backLabel, onBack }: RecordUnavailableProps) {
  const { t } = useTranslation()
  const kind = error ? errorKind(error) : "not-found"
  const canRetry = kind === "unavailable" || kind === "rate-limited" || kind === "unknown"

  let title = notFoundTitle ?? t("components.detailLayout.notFoundTitle")
  let description = notFoundDescription ?? t("components.detailLayout.notFoundDescription")
  if (kind === "forbidden") {
    title = t("components.detailLayout.forbiddenTitle")
    description = t("components.detailLayout.forbiddenDescription")
  } else if (canRetry) {
    title = t("components.detailLayout.unavailableTitle")
    description = t("components.detailLayout.unavailableDescription")
  }

  return (
    <StatusMessage variant="shell" alert icon={AlertCircle} title={title} description={description}>
      <Button data-md-back-button variant="outline" onClick={onBack}>
        <ArrowLeft className="mr-2 size-4" />
        {backLabel}
      </Button>
      {canRetry && <Button onClick={() => window.location.reload()}>{t("common.actions.tryAgain")}</Button>}
    </StatusMessage>
  )
}
