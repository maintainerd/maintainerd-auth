import DOMPurify from "dompurify"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import type { EmailTemplate } from "@/services/api/email-templates/types"

interface EmailTemplatePreviewProps {
  template: EmailTemplate
}

export function EmailTemplatePreview({ template }: EmailTemplatePreviewProps) {
  const { t } = useTranslation()
  // Template bodies are operator-authored HTML but are still untrusted at render
  // time (a lower-privileged author, or a tampered value, could inject script).
  // Sanitised as defence in depth, then isolated in a sandboxed frame.
  const safeHtml = useMemo(
    () => DOMPurify.sanitize(template.bodyHtml ?? "", { USE_PROFILES: { html: true }, WHOLE_DOCUMENT: true }),
    [template.bodyHtml],
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("branding.emailTemplates.preview.title")}</CardTitle>
        <CardDescription>{t("branding.emailTemplates.preview.description")}</CardDescription>
      </CardHeader>
      <CardContent>
        {/* A sandboxed iframe, not the console's own DOM: the template's <style>
            and inline styles cannot restyle the console, and with an empty
            sandbox nothing in it can run or reach this origin (UIX-020). */}
        <iframe
          title={t("branding.emailTemplates.preview.frameTitle")}
          sandbox=""
          srcDoc={safeHtml}
          className="h-[600px] w-full rounded-md border bg-white"
        />
      </CardContent>
    </Card>
  )
}
