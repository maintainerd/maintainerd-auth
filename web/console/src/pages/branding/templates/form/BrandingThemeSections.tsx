import { useState } from "react"
import { useFormContext } from "react-hook-form"
import type { BrandingFormData } from "@/lib/validations"
import { getAuthUiTemplate } from "@/lib/branding/authUiTemplates"
import { loginPagePreviewsFromMetadata, type LoginPagePreviewId } from "@/lib/branding/loginPageContent"
import { THEME_SECTIONS, withPrimaryColor } from "../themeTokens"
import { LoginPageSettings } from "./LoginPageSettings"
import { DEFAULT_CONSOLE_LOGO_LABEL, uploadedLogoUrl } from "./previewStyles"
import { ThemeSectionEditor } from "./ThemeSectionEditor"

/**
 * The theme sections of the branding form (UIX-016): the colour and component
 * tokens with their live previews, and the login page settings.
 */
export function BrandingThemeSections({
  savedMetadata,
  disabled,
}: {
  savedMetadata: Record<string, unknown> | null | undefined
  disabled: boolean
}) {
  const { watch, getValues, setValue, formState: { defaultValues } } = useFormContext<BrandingFormData>()
  // Which login page the previews show; a view choice, not a form value.
  const [selectedLoginPageId, setSelectedLoginPageId] = useState<LoginPagePreviewId>("login")
  const values = watch()

  const selectedTemplate = getAuthUiTemplate(values.ui_template)
  const draftLoginPages = loginPagePreviewsFromMetadata(savedMetadata).map((page) => ({
    ...page,
    ...values.login_pages[page.id],
  }))
  const selectedLoginPage =
    draftLoginPages.find((page) => page.id === selectedLoginPageId) ?? draftLoginPages[0]

  const logoLabel = values.logo_label || DEFAULT_CONSOLE_LOGO_LABEL
  const logoUrl =
    values.logo_mode === "file" ? uploadedLogoUrl(values.logo_data, values.logo_content_type) : values.logo_url || ""
  const topPanelPreviewBranding = {
    logoLabel,
    logoDetail: values.logo_detail || "",
    showLogoLabel: values.show_logo_label ?? true,
    logoUrl,
  }
  const loginTemplatePreviewBranding = {
    logoLabel: values.identity_logo_label || logoLabel,
    logoDetail: values.presentation.logoDetail,
    showLogoLabel: values.identity_show_logo_label ?? true,
    logoUrl,
  }
  const loginPageSettings = selectedLoginPage && (
    <LoginPageSettings
      pages={draftLoginPages}
      selectedPage={selectedLoginPage}
      onSelectPage={setSelectedLoginPageId}
      selectedTemplate={selectedTemplate}
      disabled={disabled}
    />
  )
  const setToken = (id: string, value: string) =>
    setValue(
      "tokens",
      id === "colors.primary"
        ? withPrimaryColor(getValues("tokens"), (defaultValues?.tokens ?? {}) as Record<string, string>, value)
        : { ...getValues("tokens"), [id]: value },
      { shouldDirty: true },
    )

  return (
    <div className="space-y-2">
      {THEME_SECTIONS.map((section) => (
        <ThemeSectionEditor
          key={section.id}
          section={section}
          tokens={values.tokens}
          previewBranding={topPanelPreviewBranding}
          loginPreviewBranding={loginTemplatePreviewBranding}
          selectedTemplate={selectedTemplate}
          selectedLoginPage={selectedLoginPage}
          loginTemplatePresentation={values.presentation}
          loginTemplateSelector={section.id === "login-template" ? loginPageSettings : undefined}
          disabled={disabled}
          onTokenChange={setToken}
        />
      ))}
    </div>
  )
}
