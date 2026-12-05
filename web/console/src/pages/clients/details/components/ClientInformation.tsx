import { useTranslation } from "react-i18next"
import { InformationCard } from "@/components/card"
import { FileKey2, ShieldCheck } from "lucide-react"
import type { ClientResponse } from "@/services/api/clients/types"
import { API_CONFIG } from "@/services/api/config"
import i18n from "@/i18n"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"

interface ClientInformationProps {
  client: ClientResponse
}

const inheritLabel = () => i18n.t("clients.information.inherit")

const ACR_LABEL_KEYS: Record<string, "clients.information.acr1" | "clients.information.acr2"> = {
  "1": "clients.information.acr1",
  "2": "clients.information.acr2",
}

function formatAcr(acr?: string | null): string {
  if (!acr) return inheritLabel()
  return ACR_LABEL_KEYS[acr] ? i18n.t(ACR_LABEL_KEYS[acr]) : acr
}

function formatPkce(requirePkce?: boolean | null): string {
  if (requirePkce == null) return inheritLabel()
  return requirePkce ? i18n.t("clients.information.required") : i18n.t("clients.configValue.disabled")
}

// Render a seconds value as "1800s · 30 min" with the coarsest exact unit.
function formatSeconds(value?: number | null): string {
  if (value == null) return inheritLabel()
  if (value % 86400 === 0) return i18n.t("clients.information.secondsDays", { value, count: value / 86400 })
  if (value % 3600 === 0) return i18n.t("clients.information.secondsHours", { value, count: value / 3600 })
  if (value % 60 === 0) return i18n.t("clients.information.secondsMinutes", { value, count: value / 60 })
  return i18n.t("clients.information.seconds", { value })
}

export function ClientInformation({ client }: ClientInformationProps) {
  const { t } = useTranslation()
  return (
    <div className="space-y-4">
      <InformationCard
        title={t("clients.information.security.title")}
        description={t("clients.information.security.description")}
        icon={ShieldCheck}
      >
        <div className="grid gap-5 md:grid-cols-2 xl:grid-cols-3">
          <DetailField label={t("clients.information.requirePkce")} value={formatPkce(client.require_pkce)} />
          <DetailField label={t("clients.information.requiredAcr")} value={formatAcr(client.required_acr)} />
          <DetailField label={t("clients.information.sessionIdleTimeout")} value={formatSeconds(client.session_idle_timeout)} />
          <DetailField label={t("clients.information.sessionAbsoluteTimeout")} value={formatSeconds(client.session_absolute_timeout)} />
        </div>
      </InformationCard>
      {client.registered_via === "dcr" && (
        <InformationCard
          title={t("clients.information.registration.title")}
          description={t("clients.information.registration.description")}
          icon={FileKey2}
        >
          <div className="grid gap-5 md:grid-cols-2 xl:grid-cols-3">
            <DetailField label={t("clients.information.registration.registeredVia")} value={t("clients.information.registration.dcr")} />
            <DetailField label={t("clients.information.registration.registeredAt")} value={formatDateTime(client.created_at, "dateTimeSeconds")} />
            <DetailField label={t("clients.information.registration.clientId")} value={client.identifier ?? EMPTY_VALUE} mono />
            {client.identifier && (
              <DetailField
                label={t("clients.information.registration.configurationEndpoint")}
                value={`${API_CONFIG.PUBLIC_BASE_URL}/oauth/register/${encodeURIComponent(client.identifier)}`}
                mono
              />
            )}
            {https(client.logo_uri) && (
              <div className="min-w-0 space-y-1">
                <p className="text-sm font-medium text-muted-foreground">{t("clients.information.registration.logo")}</p>
                <img src={client.logo_uri} alt={t("clients.information.registration.logoAlt", { name: client.display_name })} className="size-10 rounded-md object-contain" referrerPolicy="no-referrer" />
              </div>
            )}
            <LinkField label={t("clients.information.registration.privacyPolicy")} href={client.policy_uri} />
            <LinkField label={t("clients.information.registration.termsOfService")} href={client.tos_uri} />
          </div>
        </InformationCard>
      )}
    </div>
  )
}

function DetailField({
  label,
  value,
  mono,
}: {
  label: string
  value: string
  mono?: boolean
}) {
  return (
    <div className="min-w-0 space-y-1">
      <p className="text-sm font-medium text-muted-foreground">{label}</p>
      <p className={mono ? "break-all font-mono text-sm" : "break-words text-sm"}>{value}</p>
    </div>
  )
}

// A registered display link is rendered only as https, whatever was stored (UIX-109).
const https = (url?: string) => Boolean(url?.startsWith("https://"))

function LinkField({ label, href }: { label: string; href?: string }) {
  if (!https(href)) return null
  return (
    <div className="min-w-0 space-y-1">
      <p className="text-sm font-medium text-muted-foreground">{label}</p>
      <a href={href} target="_blank" rel="noopener noreferrer" className="break-all text-sm underline underline-offset-4">
        {href}
      </a>
    </div>
  )
}
