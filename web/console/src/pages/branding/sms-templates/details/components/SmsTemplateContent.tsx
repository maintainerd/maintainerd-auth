import { useTranslation } from "react-i18next"
import { Card, CardContent, CardHeader } from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { TemplateParametersCard } from "@/pages/branding/components/TemplateParametersCard"
import type { SmsTemplate } from "@/services/api/sms-templates/types"

interface SmsTemplateContentProps {
  template: SmsTemplate
}

export function SmsTemplateContent({ template }: SmsTemplateContentProps) {
  const { t } = useTranslation()
  return (
    <div className="space-y-6">
      <TemplateParametersCard
        parametersDoc={template.parametersDoc}
        description={t("branding.smsTemplates.details.parametersDescription")}
      />

      <Card>
        <CardHeader>
          <CardTitle>{t("branding.smsTemplates.details.contentTitle")}</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="space-y-4">
            <div>
              <h3 className="text-sm font-medium text-muted-foreground mb-2">{t("branding.smsTemplates.details.message")}</h3>
              <div className="rounded-md border bg-muted/50 p-4">
                <p className="text-sm whitespace-pre-wrap">{template.message}</p>
              </div>
            </div>

            <div>
              <h3 className="text-sm font-medium text-muted-foreground mb-2">{t("branding.smsTemplates.details.characterCount")}</h3>
              <p className="text-sm">{t("branding.smsTemplates.details.characters", { count: template.message.length })}</p>
            </div>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
