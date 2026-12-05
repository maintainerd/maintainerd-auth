import { useTranslation } from "react-i18next"
import { EmailTemplateListing } from "./components/EmailTemplateListing"
import { PageHeader } from "@/components/layout"

export default function EmailTemplatesPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  if (!standalone) return <EmailTemplateListing tableInCard />

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("branding.emailTemplates.page.title")}
        description={t("branding.emailTemplates.page.description")}
      />
      <EmailTemplateListing tableInCard />
    </div>
  )
}
