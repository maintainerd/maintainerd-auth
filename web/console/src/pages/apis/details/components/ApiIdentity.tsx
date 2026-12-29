import { Boxes } from "lucide-react"
import { Link } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Card, CardContent } from "@maintainerd/maintainerd-ui"
import { CopyableCode } from "@/components/inputs"
import { useCan } from "@/hooks/useAccess"
import type { Api } from "@/services/api/api/types"

/** What an app needs from this page first: the value it asks for, and the service behind it. */
export function ApiIdentity({ api }: { api: Api }) {
  const { t } = useTranslation()
  const mayReadService = useCan("service:read")
  return (
    <Card>
      <CardContent className="grid gap-6 md:grid-cols-2 md:gap-8">
        <div className="min-w-0">
          <p className="mb-2 text-sm font-medium">{t("apis.identity.identifier")}</p>
          <CopyableCode variant="block" value={api.identifier} label={t("apis.identity.identifier")} />
          <p className="mt-2 text-[13px] text-muted-foreground">{t("apis.identity.hint")}</p>
        </div>
        {api.service && (
          <div className="min-w-0">
            <p className="mb-2 text-sm font-medium">{t("apis.identity.service")}</p>
            <div className="flex items-center gap-3.5">
              <span aria-hidden className="flex size-10 shrink-0 items-center justify-center rounded-[10px] bg-muted text-muted-foreground">
                <Boxes className="size-5" />
              </span>
              <div className="min-w-0">
                <p className="text-sm font-semibold [overflow-wrap:anywhere]">{api.service.display_name}</p>
                {mayReadService && (
                  <Link to={`/services/${api.service.service_id}`} className="text-[13px] font-medium text-primary hover:underline">
                    {t("apis.identity.openService")}
                  </Link>
                )}
              </div>
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
