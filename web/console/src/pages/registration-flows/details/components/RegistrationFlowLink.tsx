import { ExternalLink, Link2, ShieldAlert, TriangleAlert } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { InformationCard } from "@/components/card"
import { CopyableCode } from "@/components/inputs"
import { useAppSelector } from "@/store/hooks"
import { API_CONFIG } from "@/services/api/config"
import { buildRegistrationUrl } from "../utils"
import type { RegistrationFlowDetail } from "@/services/api/registration-flows/types"
import { Trans, useTranslation } from "react-i18next"

interface RegistrationFlowLinkProps {
  flow: RegistrationFlowDetail
}

/**
 * The registration link is the point of a flow: an external app redirects users
 * here and whoever completes registration receives the flow's roles. It is
 * surfaced with copy + open actions, plus the two facts an operator needs —
 * renaming the flow changes this link, and deactivating the flow is the kill
 * switch.
 */
export function RegistrationFlowLink({ flow }: RegistrationFlowLinkProps) {
  // The real identity host is per-tenant and comes from the tenant bootstrap;
  // the env-derived origin is only the last-resort fallback.
  const { t } = useTranslation()
  const tenantIdentityUrl = useAppSelector((state) => state.tenant.identityUrl)
  const identityUrl = tenantIdentityUrl || API_CONFIG.IDENTITY_BASE_URL

  const clientIdentifier = flow.client?.identifier
  // System flows are invite-only: the backend refuses a self-service link for
  // them unconditionally. Composing one anyway would hand the operator a URL
  // that always fails, so there is deliberately no link to copy or open.
  const registrationUrl =
    clientIdentifier && !flow.is_system
      ? buildRegistrationUrl(identityUrl, clientIdentifier, flow.name)
      : null


  return (
    <InformationCard
      title={t("registrationFlows.link.title")}
      description={t("registrationFlows.link.description")}
      icon={Link2}
      action={
        registrationUrl ? (
          <Button variant="outline" size="sm" className="h-9 gap-2" asChild>
            <a href={registrationUrl} target="_blank" rel="noopener noreferrer">
              <ExternalLink className="size-4" />
              {t("registrationFlows.link.open")}
            </a>
          </Button>
        ) : undefined
      }
    >
      <div className="space-y-5">
        {registrationUrl ? (
          <div className="space-y-1">
            <p className="text-sm font-medium text-muted-foreground">{t("registrationFlows.link.link")}</p>
            {/* Copy sits with the value rather than in the card header, so it is
                unambiguous which text it puts on the clipboard. */}
            <CopyableCode value={registrationUrl} label={t("registrationFlows.link.copyLabel")} variant="block" />
          </div>
        ) : flow.is_system ? (
          <Alert>
            <ShieldAlert className="size-4" />
            <AlertDescription>
              {t("registrationFlows.link.systemFlow")}
            </AlertDescription>
          </Alert>
        ) : (
          <Alert>
            <TriangleAlert className="size-4" />
            <AlertDescription>
              {t("registrationFlows.link.noClient")}
            </AlertDescription>
          </Alert>
        )}

        {registrationUrl && (
          <Alert>
            <ShieldAlert className="size-4" />
            <AlertDescription>
              <Trans
                i18nKey={flow.status === "active" ? "registrationFlows.link.renameWarningActive" : "registrationFlows.link.renameWarningInactive"}
                components={{ strong: <strong /> }}
              />
            </AlertDescription>
          </Alert>
        )}
      </div>
    </InformationCard>
  )
}
