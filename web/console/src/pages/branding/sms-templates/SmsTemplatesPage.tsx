import { useTranslation } from "react-i18next"
import { SmsTemplateListing } from "./components/SmsTemplateListing"
import { PageHeader } from "@/components/layout"

export default function SmsTemplatesPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  if (!standalone) return <SmsTemplateListing tableInCard />

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("branding.smsTemplates.page.title")}
        description={t("branding.smsTemplates.page.description")}
      />
      <SmsTemplateListing tableInCard />
    </div>
  )
}
