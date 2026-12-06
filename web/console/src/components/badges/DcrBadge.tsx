import { useTranslation } from "react-i18next"
import { Badge } from "@maintainerd/maintainerd-ui"

/** Marks a client that registered itself through RFC 7591 dynamic registration (UIX-021). */
export function DcrBadge({ registeredVia }: { registeredVia?: string }) {
  const { t } = useTranslation()
  if (registeredVia !== "dcr") return null
  return (
    <Badge variant="outline" className="text-xs" title={t("components.dcrBadge.tooltip")}>
      {t("components.dcrBadge.label")}
    </Badge>
  )
}
