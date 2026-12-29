import { Settings } from "lucide-react"
import { useTranslation } from "react-i18next"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { useClientConfig } from "@/hooks/useClients"
import { EMPTY_VALUE } from "@/lib/format"
import { clientConfigName, formatClientConfigEntry, getClientConfigSections } from "../../clientConfig"
import { ListSkeleton } from "@maintainerd/maintainerd-ui"

interface ClientConfigProps {
  clientId: string
}

export function ClientConfig({ clientId }: ClientConfigProps) {
  const { t } = useTranslation()
  const { data: configData, isLoading, isError } = useClientConfig(clientId)

  const config = configData ?? {}
  const sections = getClientConfigSections(config)

  return (
    <InformationCard
      title={t("clients.config.title")}
      description={t("clients.config.description")}
      icon={Settings}
    >
      {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

      {isError && (
        <p className="py-8 text-center text-sm text-destructive">{t("clients.config.loadError")}</p>
      )}

      {configData && sections.length > 0 && (
        <div className="space-y-6">
          {sections.map((section, sectionIndex) => (
            <section key={section.title} className="space-y-4">
              {sectionIndex > 0 && <div className="border-t" />}
              <div className="space-y-0.5">
                <h3 className="text-sm font-semibold">{section.title}</h3>
                <p className="text-sm text-muted-foreground">{section.description}</p>
              </div>
              <div className="grid gap-4 md:grid-cols-2">
                {section.entries.map((entry) => (
                  <div key={entry[0]} className="space-y-1">
                    <p className="flex flex-wrap items-baseline gap-x-2 text-[13.5px] font-medium">
                      {clientConfigName(entry[0]) ?? entry[0]}
                      {clientConfigName(entry[0]) && <span className="font-mono text-xs font-normal text-muted-foreground">{entry[0]}</span>}
                    </p>
                    <p className="break-all rounded bg-muted px-2 py-1.5 font-mono text-sm">
                      {formatClientConfigEntry(entry) || EMPTY_VALUE}
                    </p>
                  </div>
                ))}
              </div>
            </section>
          ))}
        </div>
      )}

      {configData && sections.length === 0 && (
        <EmptyState
          icon={Settings}
          title={t("clients.config.emptyTitle")}
          description={t("clients.config.emptyDescription")}
        />
      )}
    </InformationCard>
  )
}
