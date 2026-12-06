import { useParams, useNavigate, useSearchParams } from "react-router-dom"
import { Users } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useTenantById } from "@/hooks/useTenants"
import { TenantHeader, TenantMembers, TenantUrls } from "./components"
import { useTranslation } from "react-i18next"

const TABS = [
  { value: "members", labelKey: "tenants.details.tabs.members", icon: Users },
] as const

type TenantDetailsTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function TenantDetailsPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()

  const requestedTab = searchParams.get("tab")
  const activeTab: TenantDetailsTab = TAB_VALUES.has(requestedTab || "")
    ? requestedTab as TenantDetailsTab
    : "members"

  const handleTabChange = (tab: string) => setSearchParams({ tab })

  const { data: tenant, isLoading, isError, error } = useTenantById(id)

  return (
    <DetailLayout
      backLabel={t("tenants.details.back")}
      onBack={() => navigate(`/tenants`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !tenant}
      notFoundTitle={t("tenants.details.notFoundTitle")}
      notFoundDescription={t("tenants.details.notFoundDescription")}
    >
      {tenant && (
        <>
          <TenantHeader tenant={tenant} tenantId={id!} />
          <TenantUrls consoleUrl={tenant.console_url} identityUrl={tenant.identity_url} />

          <DetailTabs value={activeTab} onValueChange={handleTabChange}>
            <TabsList>
              {TABS.map(({ value, labelKey, icon: Icon }) => (
                <TabsTrigger key={value} value={value} className="gap-2">
                  <Icon className="size-4" />
                  {t(labelKey)}
                </TabsTrigger>
              ))}
            </TabsList>

            <TabsContent value="members">
              <TenantMembers isSystemTenant={tenant.is_system} />
            </TabsContent>
          </DetailTabs>
        </>
      )}
    </DetailLayout>
  )
}
