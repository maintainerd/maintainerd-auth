import { Badge } from "@maintainerd/maintainerd-ui"
import { Shield } from "lucide-react"
import { useTranslation } from "react-i18next"

interface SystemBadgeProps {
  isSystem: boolean
  className?: string
}

export function SystemBadge({ isSystem, className }: SystemBadgeProps) {
  const { t } = useTranslation()
  if (!isSystem) return null

  return (
    <Badge variant="secondary" className={`text-xs ${className || ""}`}>
      <Shield className="h-3 w-3 mr-1" />
      {t("common.labels.system")}
    </Badge>
  )
}

