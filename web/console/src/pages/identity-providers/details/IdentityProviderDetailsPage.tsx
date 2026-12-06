import { useParams, useNavigate, useSearchParams } from "react-router-dom"
import { AppWindow, KeyRound, Settings2 } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useIdentityProvider } from "@/hooks/useIdentityProviders"
import {
  IdentityProviderHeader,
  IdentityProviderConnectionTab,
  IdentityProviderConfigurationTab,
  IdentityProviderClients,
} from "./components"
import { useTranslation } from "react-i18next"

const TABS = [
  { value: "connection", labelKey: "identityProviders.details.tabs.connection", icon: KeyRound },
  { value: "configuration", labelKey: "identityProviders.details.tabs.configuration", icon: Settings2 },
  { value: "connected-clients", labelKey: "identityProviders.details.tabs.connectedClients", icon: AppWindow },
] as const

const TAB_VALUES = new Set(TABS.map((tab) => tab.value))
const LEGACY_TAB_MAP: Record<string, (typeof TABS)[number]["value"]> = {
  information: "connection",
  metadata: "configuration",
  clients: "connected-clients",
}

export default function IdentityProviderDetailsPage() {
  const { providerId } = useParams<{ providerId: string }>()
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()

  const requestedTab = searchParams.get("tab") || ""
  const activeTab = TAB_VALUES.has(requestedTab as (typeof TABS)[number]["value"])
    ? requestedTab
    : LEGACY_TAB_MAP[requestedTab] ?? "connection"
  const handleTabChange = (tab: string) => setSearchParams({ tab })

  const { data: provider, isLoading, isError, error } = useIdentityProvider(providerId || "")
  const hasProvider = Boolean(provider)

  return (
    <DetailLayout
      backLabel={t("identityProviders.details.back")}
      onBack={() => navigate(`/providers/identity`)}
      isLoading={isLoading}
      error={error}
      isError={isError || (!isLoading && !hasProvider)}
      notFoundTitle={t("identityProviders.details.notFoundTitle")}
      notFoundDescription={t("identityProviders.details.notFoundDescription")}
    >
      {provider && (
        <>
          <IdentityProviderHeader provider={provider} providerId={providerId!} />

          <DetailTabs value={activeTab} onValueChange={handleTabChange}>
            <TabsList>
              {TABS.map(({ value, labelKey, icon: Icon }) => (
                <TabsTrigger key={value} value={value} className="gap-2">
                  <Icon className="size-4" />
                  {t(labelKey)}
                </TabsTrigger>
              ))}
            </TabsList>

            <TabsContent value="connection">
              <IdentityProviderConnectionTab provider={provider} />
            </TabsContent>

            <TabsContent value="configuration">
              <IdentityProviderConfigurationTab provider={provider} />
            </TabsContent>

            <TabsContent value="connected-clients">
              <IdentityProviderClients
                providerId={providerId!}
                providerName={provider.display_name}
              />
            </TabsContent>
          </DetailTabs>
        </>
      )}
    </DetailLayout>
  )
}
