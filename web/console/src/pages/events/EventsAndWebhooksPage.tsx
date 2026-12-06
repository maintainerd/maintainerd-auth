import { useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Webhook, Radio, Info } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { PageHeader } from "@/components/layout"
import { useAccessContext } from "@/hooks/useAccess"
import { hasAnyPermission } from "@/lib/access"

import WebhooksPage from "../webhooks/WebhooksPage"
import EventRoutesPage from "../event-routes/EventRoutesPage"
import EventTypesPage from "../event-types"

// Each tab is offered to whoever the backend would serve (D10): webhook
// endpoints and event routes have separate permissions; event types are
// readable with either.
const TABS = [
  { value: "webhooks", labelKey: "events.page.tabs.webhooks", icon: Webhook, any: ["webhook-endpoint:read"] },
  { value: "routes", labelKey: "events.page.tabs.routes", icon: Radio, any: ["event-route:read"] },
  { value: "types", labelKey: "events.page.tabs.types", icon: Info, any: ["webhook-endpoint:read", "event-route:read"] },
] as const

type EventsTab = typeof TABS[number]["value"]

export default function EventsAndWebhooksPage() {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()
  const { permissions } = useAccessContext()
  const tabs = TABS.filter((tab) => hasAnyPermission(permissions, tab.any))

  const requestedTab = searchParams.get("tab")
  const activeTab: EventsTab = tabs.find((tab) => tab.value === requestedTab)?.value
    ?? tabs[0]?.value
    ?? "webhooks"
  const shown = new Set<string>(tabs.map((tab) => tab.value))

  const handleTabChange = (tab: string) => setSearchParams({ tab })

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("events.page.title")}
        description={t("events.page.description")}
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

        {shown.has("webhooks") && (
          <TabsContent value="webhooks">
            <WebhooksPage standalone={false} />
          </TabsContent>
        )}
        {shown.has("routes") && (
          <TabsContent value="routes">
            <EventRoutesPage standalone={false} />
          </TabsContent>
        )}
        {shown.has("types") && (
          <TabsContent value="types">
            <EventTypesPage standalone={false} />
          </TabsContent>
        )}
      </DetailTabs>
    </div>
  )
}
