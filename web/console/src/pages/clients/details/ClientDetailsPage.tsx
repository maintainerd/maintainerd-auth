import { useParams, useNavigate, useSearchParams } from "react-router-dom"
import { AppWindow, Braces, Building2, KeyRound, Link2, Server, Settings, Shield } from "lucide-react"
import { useTranslation } from "react-i18next"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useClient } from "@/hooks/useClients"
import { ClientHeader, ClientInformation, ClientCredentials, ClientConfig, ClientMetadata, ClientApis, ClientUris, ClientIdentityProviders, ClientRoles } from "./components"

const TABS = [
  { value: "overview", labelKey: "clients.details.tabs.overview", icon: AppWindow },
  { value: "identity-providers", labelKey: "clients.details.tabs.identityProviders", icon: Building2 },
  { value: "credentials", labelKey: "clients.details.tabs.credentials", icon: KeyRound },
  { value: "config", labelKey: "clients.details.tabs.config", icon: Settings },
  { value: "uris", labelKey: "clients.details.tabs.uris", icon: Link2 },
  { value: "apis", labelKey: "clients.details.tabs.apis", icon: Server },
  { value: "roles", labelKey: "clients.details.tabs.roles", icon: Shield },
  { value: "metadata", labelKey: "clients.details.tabs.metadata", icon: Braces },
] as const

type ClientDetailsTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function ClientDetailsPage() {
  const { clientId } = useParams<{ clientId: string }>()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()

  const requestedTab = searchParams.get("tab")
  const activeTab: ClientDetailsTab = TAB_VALUES.has(requestedTab || "")
    ? requestedTab as ClientDetailsTab
    : "overview"

  const handleTabChange = (tab: string) => {
    setSearchParams({ tab })
  }

  const { data: clientData, isLoading, isError, error } = useClient(clientId || '')

  return (
    <DetailLayout
      backLabel={t("clients.details.backToClients")}
      onBack={() => navigate(`/clients`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !clientData}
      notFoundTitle={t("clients.details.notFoundTitle")}
      notFoundDescription={t("clients.details.notFoundDescription")}
    >
      <ClientHeader client={clientData!} clientId={clientId!} />

      <DetailTabs value={activeTab} onValueChange={handleTabChange}>
        <TabsList>
          {TABS.map(({ value, labelKey, icon: Icon }) => (
            <TabsTrigger key={value} value={value} className="gap-2">
              <Icon className="size-4" />
              {t(labelKey)}
            </TabsTrigger>
          ))}
        </TabsList>

        <TabsContent value="overview">
          <ClientInformation client={clientData!} />
        </TabsContent>

        <TabsContent value="identity-providers">
          <ClientIdentityProviders client={clientData!} />
        </TabsContent>

        <TabsContent value="credentials">
          <ClientCredentials client={clientData!} />
        </TabsContent>

        <TabsContent value="config">
          <ClientConfig clientId={clientId!} />
        </TabsContent>

        <TabsContent value="uris">
          <ClientUris client={clientData!} />
        </TabsContent>

        <TabsContent value="apis">
          <ClientApis clientId={clientId!} />
        </TabsContent>

        <TabsContent value="roles">
          <ClientRoles clientId={clientId!} />
        </TabsContent>

        <TabsContent value="metadata">
          <ClientMetadata clientId={clientId!} />
        </TabsContent>
      </DetailTabs>
    </DetailLayout>
  )
}
