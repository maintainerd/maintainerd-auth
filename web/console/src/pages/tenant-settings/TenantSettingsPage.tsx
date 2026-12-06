import { Building2, Gauge, FileText, Wrench } from "lucide-react"
import { useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { DetailsContainer } from "@/components/container"
import { PageHeader } from "@/components/layout"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import {
  AuditSettingsPanel,
  MaintenanceSettingsPanel,
  RateLimitSettingsPanel,
} from "./components/SettingsPanels"
import { useCan } from "@/hooks/useAccess"
import { useTenant } from "@/hooks/useTenant"
import { TenantUrls } from "@/pages/tenants/details/components/TenantUrls"
import { MembersSettings } from "@/pages/tenants/details/members/MembersSettings"

const SETTINGS_TABS = [
  {
    value: "general",
    labelKey: "tenantSettings.page.tabs.general",
    icon: Building2,
    requires: "tenant:read",
  },
  {
    value: "rate-limit",
    labelKey: "tenantSettings.page.tabs.rateLimit",
    icon: Gauge,
    requires: "tenant-setting:read",
  },
  {
    value: "audit",
    labelKey: "tenantSettings.page.tabs.audit",
    icon: FileText,
    requires: "tenant-setting:read",
  },
  {
    value: "maintenance",
    labelKey: "tenantSettings.page.tabs.maintenance",
    icon: Wrench,
    requires: "tenant-setting:read",
  },
] as const

type SettingsTab = (typeof SETTINGS_TABS)[number]["value"]

const DEFAULT_TAB: SettingsTab = "rate-limit"

function isSettingsTab(value: string | null): value is SettingsTab {
  return SETTINGS_TABS.some((tab) => tab.value === value)
}

export function TenantSettingsPage() {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()
  const { consoleUrl, identityUrl } = useTenant()
  const canReadTenant = useCan("tenant:read")
  const canReadSettings = useCan("tenant-setting:read")
  // Only the tabs the caller may read (UIX-009).
  const tabs = SETTINGS_TABS.filter((settingsTab) => (settingsTab.requires === "tenant:read" ? canReadTenant : canReadSettings))
  const defaultTab: SettingsTab = tabs[0]?.value ?? DEFAULT_TAB
  const requestedTab = searchParams.get("tab")
  const tab: SettingsTab = isSettingsTab(requestedTab) && tabs.some((settingsTab) => settingsTab.value === requestedTab) ? requestedTab : defaultTab

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <PageHeader
          title={t("tenantSettings.page.title")}
          description={t("tenantSettings.page.description")}
        />

        <Tabs
          value={tab}
          onValueChange={(value) => setSearchParams(value === defaultTab ? {} : { tab: value })}
          className="space-y-6"
        >
          <TabsList className="h-auto flex-wrap justify-start">
            {tabs.map((settingsTab) => (
              <TabsTrigger key={settingsTab.value} value={settingsTab.value} className="gap-2">
                <settingsTab.icon className="size-4" />
                {t(settingsTab.labelKey)}
              </TabsTrigger>
            ))}
          </TabsList>

          {/* This tenant's own console and login URLs, and its members (UIX-099). */}
          <TabsContent value="general" className="space-y-6">
            <TenantUrls consoleUrl={consoleUrl ?? window.location.origin} identityUrl={identityUrl} />
            <MembersSettings />
          </TabsContent>
          <TabsContent value="rate-limit">
            <RateLimitSettingsPanel />
          </TabsContent>
          <TabsContent value="audit">
            <AuditSettingsPanel />
          </TabsContent>
          <TabsContent value="maintenance">
            <MaintenanceSettingsPanel />
          </TabsContent>
        </Tabs>
      </div>
    </DetailsContainer>
  )
}
