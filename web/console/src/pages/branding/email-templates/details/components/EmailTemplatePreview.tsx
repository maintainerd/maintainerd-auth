import DOMPurify from "dompurify"
import { useMemo } from "react"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import type { EmailTemplate } from "@/services/api/email-templates/types"

interface EmailTemplatePreviewProps {
  template: EmailTemplate
}

export function EmailTemplatePreview({ template }: EmailTemplatePreviewProps) {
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
        <CardTitle>HTML Preview</CardTitle>
        <CardDescription>Preview of the email template as it will appear to recipients</CardDescription>
      </CardHeader>
      <CardContent>
        {/* A sandboxed iframe, not the console's own DOM: the template's <style>
            and inline styles cannot restyle the console, and with an empty
            sandbox nothing in it can run or reach this origin (UIX-020). */}
        <iframe
          title="Email template preview"
          sandbox=""
          srcDoc={safeHtml}
          className="h-[600px] w-full rounded-md border bg-white"
        />
      </CardContent>
    </Card>
  )
}
