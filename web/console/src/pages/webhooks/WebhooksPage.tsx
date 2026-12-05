import { useTranslation } from "react-i18next"
import { WebhookListing } from "./components/WebhookListing"
import { PageHeader } from "@/components/layout"

export default function WebhooksPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  if (!standalone) return <WebhookListing tableInCard />

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("webhooks.page.title")}
        description={t("webhooks.page.description")}
      />
      <WebhookListing tableInCard />
    </div>
  )
}
