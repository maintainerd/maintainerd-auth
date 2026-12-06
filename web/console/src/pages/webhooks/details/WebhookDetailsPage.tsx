import { useParams, useNavigate, useSearchParams, useLocation } from "react-router-dom"
import { AppWindow, Radio, History } from "lucide-react"
import { useTranslation } from "react-i18next"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useWebhook } from "@/hooks/useWebhooks"
import { WebhookHeader, WebhookInformation, WebhookEvents } from "./components"
import { WebhookDeliveries } from "./components/WebhookDeliveries"
import { WEBHOOKS_LIST_URL } from "../webhookNavigation"

const TABS = [
  { value: "overview", labelKey: "webhooks.details.tabs.overview", icon: AppWindow },
  { value: "events", labelKey: "webhooks.details.tabs.events", icon: Radio },
  { value: "deliveries", labelKey: "webhooks.details.tabs.deliveries", icon: History },
] as const

type WebhookDetailsTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function WebhookDetailsPage() {
  const { t } = useTranslation()
  const { webhookId } = useParams<{ webhookId: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const [searchParams, setSearchParams] = useSearchParams()

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? WEBHOOKS_LIST_URL
  const backLabel = navState?.backLabel ?? t("webhooks.navigation.backToList")

  const requestedTab = searchParams.get("tab")
  const activeTab: WebhookDetailsTab = TAB_VALUES.has(requestedTab || "")
    ? requestedTab as WebhookDetailsTab
    : "overview"

  const handleTabChange = (tab: string) => {
    setSearchParams({ tab })
  }

  const { data: webhook, isLoading, isError, error } = useWebhook(webhookId || "")

  return (
    <DetailLayout
      backLabel={backLabel}
      onBack={() => navigate(backTo)}
      isLoading={isLoading}
      error={error}
      isError={isError || !webhook}
      notFoundTitle={t("webhooks.details.notFoundTitle")}
      notFoundDescription={t("webhooks.details.notFoundDescription")}
    >
      {webhook && (
        <>
          <WebhookHeader webhook={webhook} webhookId={webhookId!} afterDeleteTo={backTo} />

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
              <WebhookInformation webhook={webhook} />
            </TabsContent>

            <TabsContent value="events">
              <WebhookEvents webhookId={webhookId!} />
            </TabsContent>

            <TabsContent value="deliveries">
              <WebhookDeliveries webhookId={webhookId!} />
            </TabsContent>
          </DetailTabs>
        </>
      )}
    </DetailLayout>
  )
}
