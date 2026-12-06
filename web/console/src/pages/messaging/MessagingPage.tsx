import { useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Mail, MessageSquare } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { PageHeader } from "@/components/layout"

import EmailDeliveryPage from "./email/EmailDeliveryPage"
import SMSDeliveryPage from "./sms/SMSDeliveryPage"

const TABS = [
  { value: "email", labelKey: "messaging.page.tabs.email", icon: Mail },
  { value: "sms", labelKey: "messaging.page.tabs.sms", icon: MessageSquare },
] as const

type MessagingTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function MessagingPage() {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()

  const requestedTab = searchParams.get("tab")
  const activeTab: MessagingTab = TAB_VALUES.has(requestedTab || "")
    ? requestedTab as MessagingTab
    : "email"

  const handleTabChange = (tab: string) => setSearchParams({ tab })

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("messaging.page.title")}
        description={t("messaging.page.description")}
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

        <TabsContent value="email">
          <EmailDeliveryPage standalone={false} />
        </TabsContent>
        <TabsContent value="sms">
          <SMSDeliveryPage standalone={false} />
        </TabsContent>
      </DetailTabs>
    </div>
  )
}
