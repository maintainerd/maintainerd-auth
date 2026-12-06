import { useLocation, useNavigate, useParams, useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { FileText, Eye } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useEmailTemplate } from "@/hooks/useEmailTemplates"
import { EmailTemplateHeader, EmailTemplateContent, EmailTemplatePreview } from "./components"

const TABS = [
  { value: "content", labelKey: "branding.templateDetails.tabs.content", icon: FileText },
  { value: "preview", labelKey: "branding.templateDetails.tabs.preview", icon: Eye },
] as const

const TAB_VALUES = new Set(TABS.map((tab) => tab.value))

export default function EmailTemplateDetailsPage() {
  const { templateId } = useParams<{ templateId: string }>()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const [searchParams, setSearchParams] = useSearchParams()

  const { data: template, isLoading, isError, error } = useEmailTemplate(templateId || '')
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/branding?tab=email-templates`
  const backLabel = navState?.backLabel ?? t("branding.emailTemplates.backToList")
  const requestedTab = searchParams.get("tab") || ""
  const activeTab = TAB_VALUES.has(requestedTab as (typeof TABS)[number]["value"])
    ? requestedTab
    : "content"
  const handleTabChange = (tab: string) => setSearchParams({ tab })

  return (
    <DetailLayout
      backLabel={backLabel}
      onBack={() => navigate(backTo)}
      isLoading={isLoading}
      error={error}
      isError={isError || !template}
      notFoundTitle={t("branding.emailTemplates.details.notFoundTitle")}
      notFoundDescription={t("branding.emailTemplates.details.notFoundDescription")}
    >
      {template && (
        <>
          <EmailTemplateHeader template={template} templateId={templateId!} />

          <DetailTabs value={activeTab} onValueChange={handleTabChange}>
            <TabsList>
              {TABS.map(({ value, labelKey, icon: Icon }) => (
                <TabsTrigger key={value} value={value} className="gap-2">
                  <Icon className="size-4" />
                  {t(labelKey)}
                </TabsTrigger>
              ))}
            </TabsList>

            <TabsContent value="content">
              <EmailTemplateContent template={template} />
            </TabsContent>

            <TabsContent value="preview">
              <EmailTemplatePreview template={template} />
            </TabsContent>
          </DetailTabs>
        </>
      )}
    </DetailLayout>
  )
}
