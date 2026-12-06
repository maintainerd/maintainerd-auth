import { ShieldAlert } from "lucide-react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Button } from "@maintainerd/maintainerd-ui"
import { StatusMessage } from "@/components/feedback/StatusMessage"

/**
 * In-shell state for a page the caller's permissions do not allow (UIX-009).
 * The backend refuses the requests anyway; this says so before the page loads.
 */
export function ForbiddenState() {
  const navigate = useNavigate()
  const { t } = useTranslation()
  return (
    <StatusMessage
      alert
      variant="shell"
      icon={ShieldAlert}
      tone="warning"
      title={t("components.forbiddenState.title")}
      description={t("components.forbiddenState.description")}
    >
      <Button variant="outline" onClick={() => navigate("/dashboard")}>
        {t("components.forbiddenState.backToDashboard")}
      </Button>
    </StatusMessage>
  )
}
