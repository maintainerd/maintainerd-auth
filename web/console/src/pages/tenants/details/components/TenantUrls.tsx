import { ExternalLink } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  Label,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { CopyableCode } from "@/components/inputs"
import { useTranslation } from "react-i18next"

interface TenantUrlsProps {
  consoleUrl?: string | null
  identityUrl?: string | null
}

/**
 * A tenant's console and login (hosted identity) URLs, with copy and "open in
 * a new tab". This is how root IT reaches another tenant: through its details,
 * not a console-wide switcher (UIX-099). Signing in there is a separate session
 * on that tenant's host, by design.
 */
export function TenantUrls({ consoleUrl, identityUrl }: TenantUrlsProps) {
  const { t } = useTranslation()
  if (!consoleUrl && !identityUrl) return null
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">{t("tenants.urls.title")}</CardTitle>
        <CardDescription>{t("tenants.urls.description")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {consoleUrl && (
          <div className="space-y-1">
            <Label>{t("tenants.urls.consoleUrl")}</Label>
            <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
              <CopyableCode value={consoleUrl} label={t("tenants.urls.consoleUrl")} variant="block" className="flex-1" />
              <Button asChild variant="outline" size="sm" className="self-start sm:self-auto">
                <a href={consoleUrl} target="_blank" rel="noopener noreferrer">
                  {t("tenants.urls.openConsole")}
                  <ExternalLink className="ml-2 size-3.5" />
                </a>
              </Button>
            </div>
          </div>
        )}
        {identityUrl && (
          <div className="space-y-1">
            <Label>{t("tenants.urls.loginUrl")}</Label>
            <CopyableCode value={identityUrl} label={t("tenants.urls.loginUrl")} variant="block" />
          </div>
        )}
      </CardContent>
    </Card>
  )
}
