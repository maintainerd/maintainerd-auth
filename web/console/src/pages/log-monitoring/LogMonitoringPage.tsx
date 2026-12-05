import { useTranslation } from "react-i18next"
import { AuthEventListing } from "./components/AuthEventListing"
import { PageHeader } from "@/components/layout"

export default function LogMonitoringPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  if (!standalone) return <AuthEventListing tableInCard />

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("logMonitoring.page.title")}
        description={t("logMonitoring.page.description")}
      />
      <AuthEventListing tableInCard />
    </div>
  )
}
