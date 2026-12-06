import { Braces } from "lucide-react"
import { useTranslation } from "react-i18next"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { useClientConfig } from "@/hooks/useClients"
import { EMPTY_VALUE } from "@/lib/format"
import { formatClientConfigValue, getClientMetadataEntries } from "../../clientConfig"
import { ListSkeleton } from "@maintainerd/maintainerd-ui"

interface ClientMetadataProps {
  clientId: string
}

export function ClientMetadata({ clientId }: ClientMetadataProps) {
  const { t } = useTranslation()
  const { data: configData, isLoading, isError } = useClientConfig(clientId)

  const metadataEntries = getClientMetadataEntries(configData ?? {})

  return (
    <InformationCard
      title={t("clients.metadata.title")}
      description={t("clients.metadata.description")}
      icon={Braces}
    >
      {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

      {isError && (
        <p className="py-8 text-center text-sm text-destructive">{t("clients.metadata.loadError")}</p>
      )}

      {configData && metadataEntries.length > 0 && (
        <div className="grid gap-4 md:grid-cols-2">
          {metadataEntries.map(([key, value]) => (
            <div key={key} className="space-y-1">
              <p className="font-mono text-sm font-medium text-muted-foreground">{key}</p>
              <p className="break-all rounded bg-muted px-2 py-1.5 font-mono text-sm">
                {formatClientConfigValue(value) || EMPTY_VALUE}
              </p>
            </div>
          ))}
        </div>
      )}

      {configData && metadataEntries.length === 0 && (
        <EmptyState
          icon={Braces}
          title={t("clients.metadata.emptyTitle")}
          description={t("clients.metadata.emptyDescription")}
        />
      )}
    </InformationCard>
  )
}
