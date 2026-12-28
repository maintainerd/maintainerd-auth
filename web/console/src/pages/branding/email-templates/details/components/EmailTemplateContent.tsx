import { useTranslation } from "react-i18next"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { TemplateParametersCard } from "@/pages/branding/components/TemplateParametersCard"
import type { EmailTemplate } from "@/services/api/email-templates/types"

interface EmailTemplateContentProps {
  template: EmailTemplate
}

export function EmailTemplateContent({ template }: EmailTemplateContentProps) {
  const { t } = useTranslation()
  return (
    <div className="space-y-6">
      <TemplateParametersCard
        parametersDoc={template.parametersDoc}
        description={t("branding.emailTemplates.details.parametersDescription")}
      />

      <Card>
        <CardHeader>
          <CardTitle>{t("branding.emailTemplates.details.contentTitle")}</CardTitle>
          <CardDescription>{t("branding.emailTemplates.details.contentDescription")}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="space-y-1">
            <p className="text-sm font-medium">{t("branding.emailTemplates.details.subject")}</p>
            <p className="text-sm text-muted-foreground">{template.subject}</p>
          </div>

          <div className="space-y-1">
            <p className="text-sm font-medium">{t("branding.emailTemplates.details.bodyHtml")}</p>
            <pre className="p-4 bg-muted rounded-md overflow-x-auto text-xs">
              <code>{template.bodyHtml}</code>
            </pre>
          </div>

          <div className="space-y-1">
            <p className="text-sm font-medium">{t("branding.emailTemplates.details.bodyPlain")}</p>
            <pre className="p-4 bg-muted rounded-md overflow-x-auto text-xs whitespace-pre-wrap">
              <code>{template.bodyPlain}</code>
            </pre>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
