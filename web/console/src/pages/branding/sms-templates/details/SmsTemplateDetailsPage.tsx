import { useLocation, useNavigate, useParams, useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { FileText } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useSmsTemplate } from "@/hooks/useSmsTemplates"
import { SmsTemplateHeader, SmsTemplateContent } from "./components"

const TABS = [
  { value: "content", labelKey: "branding.templateDetails.tabs.content", icon: FileText },
] as const

const TAB_VALUES = new Set(TABS.map((tab) => tab.value))

export default function SmsTemplateDetailsPage() {
  const { templateId } = useParams<{ templateId: string }>()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const [searchParams, setSearchParams] = useSearchParams()
  const { data: template, isLoading, isError, error } = useSmsTemplate(templateId || '')
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/branding?tab=sms-templates`
  const backLabel = navState?.backLabel ?? t("branding.smsTemplates.backToList")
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
      notFoundTitle={t("branding.smsTemplates.details.notFoundTitle")}
      notFoundDescription={t("branding.smsTemplates.details.notFoundDescription")}
    >
      {template && (
        <>
          <SmsTemplateHeader template={template} templateId={templateId!} />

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
              <SmsTemplateContent template={template} />
            </TabsContent>
          </DetailTabs>
        </>
      )}
    </DetailLayout>
  )
}
