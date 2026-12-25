import { useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { ClipboardList, TrendingUp } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { PageHeader } from "@/components/layout"
import { useAccessContext } from "@/hooks/useAccess"
import { hasAnyPermission } from "@/lib/access"

import LogMonitoringPage from "../log-monitoring/LogMonitoringPage"
import AuditLogPage from "../audit-log/AuditLogPage"

// Each tab is offered to whoever the backend would serve (UIX-276): the sign-in
// log needs auth_event:read, the audit log audit:read.
const TABS = [
  { value: "logs", labelKey: "monitoring.page.tabs.logs", icon: TrendingUp, any: ["auth_event:read"] },
  { value: "audit", labelKey: "monitoring.page.tabs.audit", icon: ClipboardList, any: ["audit:read"] },
] as const

type MonitoringTab = typeof TABS[number]["value"]

export default function MonitoringPage() {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()

  const { permissions } = useAccessContext()
  const tabs = TABS.filter((tab) => hasAnyPermission(permissions, tab.any))
  const shown = new Set<string>(tabs.map((tab) => tab.value))

  // The requested tab if permitted, else the first permitted one.
  const requestedTab = searchParams.get("tab")
  const activeTab: MonitoringTab = tabs.find((tab) => tab.value === requestedTab)?.value
    ?? tabs[0]?.value
    ?? "logs"

  const handleTabChange = (tab: string) => setSearchParams({ tab })

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("monitoring.page.title")}
        description={t("monitoring.page.description")}
      />

      <DetailTabs value={activeTab} onValueChange={handleTabChange}>
        <TabsList>
          {tabs.map(({ value, labelKey, icon: Icon }) => (
            <TabsTrigger key={value} value={value} className="gap-2">
              <Icon className="size-4" />
              {t(labelKey)}
            </TabsTrigger>
          ))}
        </TabsList>

        {shown.has("logs") && (
          <TabsContent value="logs">
            <LogMonitoringPage standalone={false} />
          </TabsContent>
        )}
        {shown.has("audit") && (
          <TabsContent value="audit">
            <AuditLogPage standalone={false} />
          </TabsContent>
        )}
      </DetailTabs>
    </div>
  )
}
