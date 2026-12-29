import DOMPurify from "dompurify"
import { useMemo } from "react"
import { useTranslation } from "react-i18next"
import { useTenant } from "@/hooks/useTenant"
import { savedThemeFromMetadata, themeValues } from "@maintainerd/auth-platform/theme/theme"
import { resolveBrandingLogoUrl } from "@/utils/branding"
import { fillWithSamples } from "../../sampleEmail"

/** An email the way a person gets it, with the look of the active theme and sample values. */
export function EmailFrame({ html, className }: { html: string; className?: string }) {
  const { t } = useTranslation()
  const { currentTenant } = useTenant()
  const branding = currentTenant?.branding

  // Template bodies are operator-authored HTML but are still untrusted at render
  // time (a lower-privileged author, or a tampered value, could inject script).
  // Sanitised as defence in depth, then isolated in a sandboxed frame.
  const safeHtml = useMemo(() => {
    const look = themeValues(savedThemeFromMetadata(branding?.metadata))
    const filled = fillWithSamples(html, {
      Organization: currentTenant?.display_name || currentTenant?.name || "Acme",
      CompanyName: branding?.company_name || "Maintainerd",
      LogoURL: resolveBrandingLogoUrl(branding?.logo_url) ?? "",
      BrandColor: look["colors.primary"],
      BrandTextColor: look["colors.onPrimary"] ?? "#ffffff",
    })
    return DOMPurify.sanitize(filled, { USE_PROFILES: { html: true }, WHOLE_DOCUMENT: true })
  }, [html, branding, currentTenant?.display_name, currentTenant?.name])

  return (
    // A sandboxed iframe, not the console's own DOM: the template's <style>
    // and inline styles cannot restyle the console, and with an empty
    // sandbox nothing in it can run or reach this origin (UIX-020).
    <iframe title={t("branding.emailTemplates.preview.frameTitle")} sandbox="" srcDoc={safeHtml} className={className} />
  )
}
