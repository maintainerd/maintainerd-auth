import type { ReactNode } from "react"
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
import { EmailFrame } from "./EmailFrame"

interface EmailTemplateContentProps {
  template: EmailTemplate
}

/** The message as people get it, beside what it is made of. */
export function EmailTemplateContent({ template }: EmailTemplateContentProps) {
  const { t } = useTranslation()
  return (
    <div className="grid items-start gap-6 lg:grid-cols-2">
      <figure className="space-y-3 lg:sticky lg:top-20">
        <div className="overflow-hidden rounded-xl border bg-card shadow-sm">
          <div className="border-b px-5 py-3.5">
            <p className="text-[12.5px] text-muted-foreground">{t("branding.emailTemplates.details.subject")}</p>
            <p className="text-sm font-semibold [overflow-wrap:anywhere]">{template.subject}</p>
          </div>
          <EmailFrame html={template.bodyHtml ?? ""} className="block h-90 w-full bg-white" />
        </div>
        <figcaption className="text-[13px] text-muted-foreground">{t("branding.emailTemplates.details.sampleNote")}</figcaption>
      </figure>

      <div className="min-w-0 space-y-6">
        <Card>
          <CardHeader>
            <CardTitle>{t("branding.emailTemplates.details.contentTitle")}</CardTitle>
            <CardDescription>{t("branding.emailTemplates.details.contentDescription")}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-6">
            <Part label={t("branding.emailTemplates.details.subject")}>
              <p className="text-sm text-muted-foreground">{template.subject}</p>
            </Part>
            <Part label={t("branding.emailTemplates.details.bodyHtml")}>
              <pre className={CODE}><code>{template.bodyHtml}</code></pre>
            </Part>
            <Part label={t("branding.emailTemplates.details.bodyPlain")}>
              <pre className={CODE}><code>{template.bodyPlain}</code></pre>
            </Part>
          </CardContent>
        </Card>

        <TemplateParametersCard
          parametersDoc={template.parametersDoc}
          description={t("branding.emailTemplates.details.parametersDescription")}
        />
      </div>
    </div>
  )
}

const CODE = "rounded-md bg-muted p-4 text-xs whitespace-pre-wrap [overflow-wrap:anywhere]"

function Part({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="space-y-1">
      <p className="text-sm font-medium">{label}</p>
      {children}
    </div>
  )
}
