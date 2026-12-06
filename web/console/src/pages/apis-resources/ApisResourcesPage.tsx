import { ScrollText, Server, Waypoints } from "lucide-react"
import { useNavigate, useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { DetailTabs } from "@/components/details/DetailTabs"
import { PageHeader } from "@/components/layout"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { ServiceListing } from "@/pages/services/components/ServiceListing"
import { ApiListing } from "@/pages/apis/components/ApiListing"
import { PolicyListing } from "@/pages/policies/components/PolicyListing"

const TABS = [
  { value: "services", labelKey: "apis.resourcesPage.tabs.services", icon: Server },
  { value: "apis", labelKey: "apis.resourcesPage.tabs.apis", icon: Waypoints },
  { value: "policies", labelKey: "apis.resourcesPage.tabs.policies", icon: ScrollText },
] as const

export type ApisResourcesTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function ApisResourcesPage({
  defaultTab = "services",
}: {
  defaultTab?: ApisResourcesTab
}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()

  const requestedTab = searchParams.get("tab")
  const activeTab: ApisResourcesTab = TAB_VALUES.has(requestedTab || "")
    ? requestedTab as ApisResourcesTab
    : defaultTab

  const handleTabChange = (tab: string) => {
    navigate(`/apis-resources?tab=${tab}`)
  }

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("apis.resourcesPage.title")}
        description={t("apis.resourcesPage.description")}
      />

      <DetailTabs value={activeTab} onValueChange={handleTabChange}>
        <TabsList>
          {TABS.map(({ value, labelKey, icon: Icon }) => (
            <TabsTrigger key={value} value={value} className="gap-2">
              <Icon className="size-4" />
              {t(labelKey)}
            </TabsTrigger>
          ))}
        </TabsList>

        <TabsContent value="services">
          <ServiceListing tableInCard />
        </TabsContent>
        <TabsContent value="apis">
          <ApiListing tableInCard />
        </TabsContent>
        <TabsContent value="policies">
          <PolicyListing tableInCard />
        </TabsContent>
      </DetailTabs>
    </div>
  )
}
