import { Link2 } from "lucide-react"
import { useTranslation } from "react-i18next"
import { formatDateTime } from "@/lib/format"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { Badge } from "@maintainerd/maintainerd-ui"
import type { ClientResponse, ClientUriType } from "@/services/api/clients/types"
import { getClientTypeCapability } from "../../form/clientTypeConfig"

const formatTimestamp = (value: string) => formatDateTime(value, "dateTimeSeconds")

interface ClientUrisProps {
  client: ClientResponse
}

// login_uri and origin_uri are legacy types the API no longer accepts; stored
// rows are still listed so nothing disappears silently.
const URI_KEYS = {
  "login_uri": "loginUri",
  "redirect_uri": "redirectUri",
  "origin_uri": "originUri",
  "logout_uri": "logoutUri",
  "cors_origin_uri": "corsOriginUri",
} as const satisfies Record<ClientUriType, string>

export function ClientUris({ client }: ClientUrisProps) {
  const { t } = useTranslation()
  const uris = client.uris ?? []
  const capability = getClientTypeCapability(client.client_type)
  const orderedTypes: ClientUriType[] = [
    ...(capability.showRedirectUris ? ["redirect_uri" as ClientUriType] : []),
    ...(capability.showLogoutUrls ? ["logout_uri" as ClientUriType] : []),
    ...(capability.showCors ? ["cors_origin_uri" as ClientUriType] : []),
  ]
  const remainingTypes = [...new Set(uris.map((uri) => uri.type))]
    .filter((type) => !orderedTypes.includes(type))
  const visibleTypes = [...orderedTypes, ...remainingTypes]
    .filter((type) => uris.some((uri) => uri.type === type))

  return (
    <InformationCard
      title={t("clients.uris.title")}
      description={t("clients.uris.description")}
      icon={Link2}
    >
      {uris.length > 0 ? (
        <div className="space-y-5">
          {visibleTypes.map((type) => (
            <section key={type} className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <h4 className="text-sm font-semibold">{URI_KEYS[type] ? t(`clients.uris.types.${URI_KEYS[type]}.label`) : type}</h4>
                  <p className="text-sm text-muted-foreground">{URI_KEYS[type] ? t(`clients.uris.types.${URI_KEYS[type]}.description`) : t("clients.uris.fallbackDescription")}</p>
                </div>
                <Badge variant="outline" className="text-xs">
                  {uris.filter((uri) => uri.type === type).length}
                </Badge>
              </div>

              <div className="space-y-2">
                {uris.filter((uri) => uri.type === type).map((uri) => (
                  <div data-md-listing-nested key={uri.uri_id} className="rounded-md border bg-background p-3">
                    <div className="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
                      <code className="break-all rounded bg-muted px-2 py-1.5 font-mono text-sm">
                        {uri.uri}
                      </code>
                      <Badge variant="secondary" className="w-fit shrink-0 text-xs">
                        {uri.type}
                      </Badge>
                    </div>
                    <div className="mt-3 grid gap-3 border-t pt-3 text-xs text-muted-foreground md:grid-cols-3">
                      <div>
                        <span className="font-medium">{t("clients.uris.uriUuid")}</span>
                        <p className="break-all font-mono">{uri.uri_id}</p>
                      </div>
                      <div>
                        <span className="font-medium">{t("clients.uris.created")}</span>
                        <p>{formatTimestamp(uri.created_at)}</p>
                      </div>
                      <div>
                        <span className="font-medium">{t("clients.uris.lastUpdated")}</span>
                        <p>{formatTimestamp(uri.updated_at)}</p>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </section>
          ))}
        </div>
      ) : (
        <EmptyState
          icon={Link2}
          title={t("clients.uris.emptyTitle")}
          description={t("clients.uris.emptyDescription")}
        />
      )}
    </InformationCard>
  )
}
