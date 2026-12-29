import { useLocation, useNavigate, useParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { DetailLayout } from "@/components/details"
import { useSmsTemplate } from "@/hooks/useSmsTemplates"
import { SmsTemplateHeader, SmsTemplateContent } from "./components"

export default function SmsTemplateDetailsPage() {
  const { templateId } = useParams<{ templateId: string }>()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { data: template, isLoading, isError, error } = useSmsTemplate(templateId || '')
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/branding?tab=sms-templates`
  const backLabel = navState?.backLabel ?? t("branding.smsTemplates.backToList")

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
          <SmsTemplateContent template={template} />
        </>
      )}
    </DetailLayout>
  )
}
