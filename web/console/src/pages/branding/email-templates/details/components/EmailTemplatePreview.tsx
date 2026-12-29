import { useTranslation } from "react-i18next"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import type { EmailTemplate } from "@/services/api/email-templates/types"
import { EmailFrame } from "./EmailFrame"

interface EmailTemplatePreviewProps {
  template: EmailTemplate
}

export function EmailTemplatePreview({ template }: EmailTemplatePreviewProps) {
  const { t } = useTranslation()

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("branding.emailTemplates.preview.title")}</CardTitle>
        <CardDescription>{t("branding.emailTemplates.preview.description")}</CardDescription>
      </CardHeader>
      <CardContent>
        <EmailFrame html={template.bodyHtml ?? ""} className="h-[600px] w-full rounded-md border bg-white" />
      </CardContent>
    </Card>
  )
}
