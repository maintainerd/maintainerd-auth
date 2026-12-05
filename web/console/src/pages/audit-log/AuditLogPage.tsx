import { ClipboardList } from "lucide-react"
import { useTranslation } from "react-i18next"
import { PageHeader } from "@/components/layout"
import { AuditLogListing } from "./components"

export default function AuditLogPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  if (!standalone) return <AuditLogListing tableInCard />

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("auditLog.page.title")}
        description={t("auditLog.page.description")}
        icon={ClipboardList}
      />
      <AuditLogListing tableInCard />
    </div>
  )
}
