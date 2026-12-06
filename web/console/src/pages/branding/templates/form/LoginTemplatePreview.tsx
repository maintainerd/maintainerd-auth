import { type CSSProperties, useState } from "react"
import { useTranslation } from "react-i18next"
import { ChevronDown, Eye, Hash, LayoutTemplate, Lock, Mail, Maximize2, Phone, Trash2, X } from "lucide-react"
import { Button } from "@maintainerd/maintainerd-ui"
import type { AuthUiTemplatePresentation, AuthUiTemplate, LoginFormLogoPlacement } from "@/lib/branding/authUiTemplates"
import type { LoginPageElement, LoginPagePreview } from "@/lib/branding/loginPageContent"
import { InputPreviewField } from "./InputPreviews"
import { LoginVisualPanel, BrandPreviewLockup } from "./LoginVisualPanel"
import { withAlpha, styleForComponent, componentValue, type TopPanelPreviewBranding } from "./previewStyles"

export function LoginTemplateThemePreview({
  tokens,
  branding,
  template,
  page,
  presentation,
}: {
  tokens: Record<string, string>
  branding: TopPanelPreviewBranding
  template: AuthUiTemplate
  page: LoginPagePreview
  presentation: AuthUiTemplatePresentation
}) {
  const { t } = useTranslation()
  const [isFullscreenOpen, setIsFullscreenOpen] = useState(false)
  const pageStyle: CSSProperties = {
    backgroundColor: tokens["colors.authPageBackground"],
    color: tokens["colors.authFormPanelText"],
    fontFamily: tokens["font.family"],
  }
  const panelStyle: CSSProperties = {
    backgroundColor: tokens["colors.authVisualPanelBackground"],
    color: tokens["colors.authVisualPanelText"],
  }
  const formPanelStyle: CSSProperties = {
    backgroundColor: tokens["colors.authFormPanelBackground"],
    borderColor: tokens["colors.authFormPanelBorder"],
    color: tokens["colors.authFormPanelText"],
    borderRadius: componentValue(tokens, "card", "borderRadius"),
  }
  const inputStyle = styleForComponent(tokens, "input")
  const primaryButtonStyle = styleForComponent(tokens, "primaryButton")
  const secondaryButtonStyle = styleForComponent(tokens, "secondaryButton")

  return (
    <div className="overflow-hidden rounded-md border" style={{ ...pageStyle, borderColor: tokens["colors.border"] }}>
      <div className="flex items-center justify-between border-b px-4 py-3" style={{ borderColor: tokens["colors.authFormPanelBorder"] }}>
        <div className="flex min-w-0 items-center gap-2">
          <LayoutTemplate className="size-4 shrink-0" />
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold">{template.label}</p>
            <p className="truncate text-xs" style={{ color: tokens["colors.textMuted"] }}>
              {t("branding.themes.previews.login.shell", { layout: template.layout.replace("_", " ") })}
            </p>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-8 gap-2"
            onClick={() => setIsFullscreenOpen(true)}
          >
            <Maximize2 className="size-3.5" />
            {t("branding.themes.previews.login.fullscreen")}
          </Button>
        </div>
      </div>
      <LoginTemplatePreviewCanvas
        template={template}
        branding={branding}
        pageStyle={pageStyle}
        panelStyle={panelStyle}
        formPanelStyle={formPanelStyle}
        inputStyle={inputStyle}
        primaryButtonStyle={primaryButtonStyle}
        secondaryButtonStyle={secondaryButtonStyle}
        tokens={tokens}
        page={page}
        presentation={presentation}
      />
      {isFullscreenOpen && (
        <div className="fixed inset-0 z-50 overflow-hidden" style={pageStyle}>
          <Button
            type="button"
            variant="outline"
            size="icon"
            className="absolute right-4 top-4 z-20 size-10 shadow-sm"
            onClick={() => setIsFullscreenOpen(false)}
            aria-label={t("branding.themes.previews.login.exitFullscreen")}
          >
            <X className="size-4" />
          </Button>
          <LoginTemplatePreviewCanvas
            template={template}
            branding={branding}
            pageStyle={pageStyle}
            panelStyle={panelStyle}
            formPanelStyle={formPanelStyle}
            inputStyle={inputStyle}
            primaryButtonStyle={primaryButtonStyle}
            secondaryButtonStyle={secondaryButtonStyle}
            tokens={tokens}
            page={page}
            presentation={presentation}
            fullscreen
          />
        </div>
      )}
    </div>
  )
}

function LoginTemplatePreviewCanvas({
  template,
  branding,
  pageStyle,
  panelStyle,
  formPanelStyle,
  inputStyle,
  primaryButtonStyle,
  secondaryButtonStyle,
  tokens,
  page,
  presentation,
  fullscreen,
}: {
  template: AuthUiTemplate
  branding: TopPanelPreviewBranding
  pageStyle: CSSProperties
  panelStyle: CSSProperties
  formPanelStyle: CSSProperties
  inputStyle: CSSProperties
  primaryButtonStyle: CSSProperties
  secondaryButtonStyle: CSSProperties
  tokens: Record<string, string>
  page: LoginPagePreview
  presentation: AuthUiTemplatePresentation
  fullscreen?: boolean
}) {
  const canvasHeightClass = fullscreen ? "h-full min-h-0" : "min-h-[440px]"
  const visualPanel = (
    <LoginVisualPanel
      branding={branding}
      template={template}
      style={panelStyle}
      tokens={tokens}
      presentation={presentation}
      visualStyle={presentation.splitShowcaseVisualStyle}
    />
  )
  const form = (
    <LoginFormSample
      branding={branding}
      formPanelStyle={formPanelStyle}
      inputStyle={inputStyle}
      primaryButtonStyle={primaryButtonStyle}
      secondaryButtonStyle={secondaryButtonStyle}
      tokens={tokens}
      page={page}
      logoDetail={presentation.logoDetail}
      logoPlacement={
        template.previewVariant === "split-showcase"
          ? "none"
          : template.previewVariant === "editorial-cover"
            ? "none"
            : presentation.logoPlacement
      }
    />
  )
  const editorialForm = (
    <LoginFormSample
      branding={branding}
      formPanelStyle={formPanelStyle}
      inputStyle={inputStyle}
      primaryButtonStyle={primaryButtonStyle}
      secondaryButtonStyle={secondaryButtonStyle}
      tokens={tokens}
      page={page}
      logoDetail={presentation.logoDetail}
      logoPlacement="none"
    />
  )
  const embeddedForm = (
    <LoginFormSample
      branding={branding}
      formPanelStyle={formPanelStyle}
      inputStyle={inputStyle}
      primaryButtonStyle={primaryButtonStyle}
      secondaryButtonStyle={secondaryButtonStyle}
      tokens={tokens}
      page={page}
      logoDetail={presentation.logoDetail}
      logoPlacement="inside-form"
      embedded
    />
  )

  if (template.previewVariant === "split-showcase") {
    return (
      <div className={`grid ${canvasHeightClass} lg:grid-cols-[0.95fr_1.05fr]`} style={pageStyle}>
        {visualPanel}
        <div className="flex items-center justify-center p-6">{form}</div>
      </div>
    )
  }

  if (template.previewVariant === "editorial-cover") {
    return (
      <div className={`grid ${canvasHeightClass} lg:grid-cols-[1.05fr_0.95fr]`} style={pageStyle}>
        <div className="flex min-h-[440px] flex-col p-6">
          <div className="shrink-0">
            <BrandPreviewLockup branding={branding} logoDetail={presentation.logoDetail} />
          </div>
          <div className="flex flex-1 items-center justify-center py-6">
            {editorialForm}
          </div>
        </div>
        {visualPanel}
      </div>
    )
  }

  if (template.previewVariant === "stepper-flow") {
    return (
      <div className={`flex ${canvasHeightClass} flex-col items-center justify-center p-6 md:p-10`} style={pageStyle}>
        <div
          className="grid w-full max-w-sm items-stretch overflow-hidden rounded-md border md:min-h-[440px] md:max-w-4xl md:grid-cols-2"
          style={{ ...formPanelStyle, boxShadow: tokens["effects.authFormPanelShadow"] }}
        >
          <main className="flex min-h-[440px] items-center justify-center p-6 md:p-8">
            <div className="w-full max-w-sm">{embeddedForm}</div>
          </main>
          <div className="hidden min-h-[440px] md:block md:h-full">
            {visualPanel}
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className={`flex ${canvasHeightClass} items-center justify-center p-6`} style={pageStyle}>
      {form}
    </div>
  )
}

function LoginFormSample({
  branding,
  formPanelStyle,
  inputStyle,
  primaryButtonStyle,
  secondaryButtonStyle,
  tokens,
  page,
  logoPlacement = "inside-form",
  embedded,
  logoDetail,
}: {
  branding: TopPanelPreviewBranding
  formPanelStyle: CSSProperties
  inputStyle: CSSProperties
  primaryButtonStyle: CSSProperties
  secondaryButtonStyle: CSSProperties
  tokens: Record<string, string>
  page: LoginPagePreview
  logoPlacement?: LoginFormLogoPlacement | "none"
  embedded?: boolean
  logoDetail?: string
}) {
  const content = (
    <>
      {logoPlacement === "inside-form" && <BrandPreviewLockup branding={branding} logoDetail={logoDetail} centered />}
      <div className="space-y-1 text-center">
        <p className="text-2xl font-semibold tracking-tight">{page.title}</p>
        <p className="text-sm" style={{ color: tokens["colors.textMuted"] }}>
          {page.subtitle}
        </p>
      </div>
      <div className="space-y-4">
        {page.elements.map((element, index) => (
          <LoginTemplatePreviewElement
            key={`${element.type}-${index}`}
            element={element}
            inputStyle={inputStyle}
            primaryButtonStyle={primaryButtonStyle}
            secondaryButtonStyle={secondaryButtonStyle}
            tokens={tokens}
          />
        ))}
      </div>
    </>
  )

  if (!embedded && logoPlacement === "above-form") {
    return (
      <div className="w-full max-w-md space-y-4">
        <BrandPreviewLockup branding={branding} logoDetail={logoDetail} centered />
        <div
          className="w-full space-y-6 rounded-md border p-7"
          style={{ ...formPanelStyle, boxShadow: tokens["effects.authFormPanelShadow"] }}
        >
          {content}
        </div>
      </div>
    )
  }

  return (
    <div
      className={`${embedded ? "" : "w-full max-w-md rounded-md border p-7"} space-y-6`}
      style={embedded ? undefined : { ...formPanelStyle, boxShadow: tokens["effects.authFormPanelShadow"] }}
    >
      {content}
    </div>
  )
}

function LoginTemplatePreviewElement({
  element,
  inputStyle,
  primaryButtonStyle,
  secondaryButtonStyle,
  tokens,
}: {
  element: LoginPageElement
  inputStyle: CSSProperties
  primaryButtonStyle: CSSProperties
  secondaryButtonStyle: CSSProperties
  tokens: Record<string, string>
}) {
  if (element.type === "field") {
    const icon = element.kind === "password"
      ? <Lock className="size-4" />
      : element.kind === "email"
        ? <Mail className="size-4" />
        : element.kind === "tel"
          ? <Phone className="size-4" />
          : element.kind === "code"
            ? <Hash className="size-4" />
            : undefined
    return (
      <InputPreviewField
        label={element.label}
        value={element.value ?? ""}
        icon={icon}
        rightIcon={element.kind === "password" ? <Eye className="size-4" /> : undefined}
        labelAction={element.labelAction}
        style={inputStyle}
      />
    )
  }

  if (element.type === "readonly") {
    return <InputPreviewField label={element.label} value={element.value} style={{ ...inputStyle, color: tokens["colors.textMuted"] }} />
  }

  if (element.type === "select") {
    return (
      <InputPreviewField
        label={element.label}
        value={element.value}
        rightIcon={<ChevronDown className="size-4" />}
        style={inputStyle}
      />
    )
  }

  if (element.type === "button") {
    const buttonStyle = !element.variant || element.variant === "primary"
      ? primaryButtonStyle
      : element.variant === "ghost"
        ? {
            backgroundColor: "transparent",
            borderColor: "transparent",
            color: primaryButtonStyle.backgroundColor,
          }
        : secondaryButtonStyle
    return (
      <button type="button" className="h-10 w-full px-5 text-sm font-medium" style={buttonStyle}>
        {element.label}
      </button>
    )
  }

  if (element.type === "link") {
    // With a prefix the row reads as a sentence and only the label is the
    // action; without one it is a plain standalone link.
    if (element.prefix) {
      return (
        <p className="text-center text-sm" style={{ color: tokens["colors.textMuted"] }}>
          {element.prefix}{" "}
          <span className="font-medium text-primary underline-offset-4">{element.label}</span>
        </p>
      )
    }
    return <p className="text-center text-sm font-medium text-primary underline-offset-4">{element.label}</p>
  }

  if (element.type === "divider") {
    return (
      <div className="flex items-center gap-3">
        <span className="h-px flex-1" style={{ backgroundColor: tokens["colors.border"] }} />
        <span className="text-xs" style={{ color: tokens["colors.textMuted"] }}>{element.label}</span>
        <span className="h-px flex-1" style={{ backgroundColor: tokens["colors.border"] }} />
      </div>
    )
  }

  if (element.type === "checkbox") {
    return (
      <div className="flex items-start gap-2 rounded-md border p-3 text-sm" style={{ borderColor: inputStyle.borderColor }}>
        <span className="mt-0.5 size-4 rounded border" style={{ backgroundColor: inputStyle.backgroundColor, borderColor: inputStyle.borderColor }} />
        <span>{element.label}</span>
      </div>
    )
  }

  if (element.type === "alert") {
    const alertColor = element.tone === "warning" ? "#f59e0b" : element.tone === "info" ? "#2563eb" : "#dc2626"
    return (
      <div className="rounded-md border p-3 text-sm" style={{ borderColor: withAlpha(alertColor, 0.35), backgroundColor: withAlpha(alertColor, 0.1) }}>
        {element.text}
      </div>
    )
  }

  if (element.type === "section") {
    return (
      <div className="rounded-md border p-3" style={{ borderColor: inputStyle.borderColor }}>
        <p className="text-sm font-medium">{element.title}</p>
        {element.description && <p className="mt-1 text-xs" style={{ color: tokens["colors.textMuted"] }}>{element.description}</p>}
      </div>
    )
  }

  if (element.type === "scope-list") {
    return (
      <div className="grid gap-2">
        {element.items.map((item) => (
          <div key={item} className="rounded-md border px-3 py-2 font-mono text-xs" style={{ borderColor: inputStyle.borderColor }}>
            {item}
          </div>
        ))}
      </div>
    )
  }

  if (element.type === "tile-list") {
    return (
      <div className={element.columns === 1 ? "grid gap-2" : "grid gap-2 sm:grid-cols-2"}>
        {element.items.map((item) => (
          <div key={item.title} className="rounded-md border p-3" style={{ borderColor: inputStyle.borderColor }}>
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <p className="text-xs font-medium">{item.title}</p>
                {item.description && <p className="text-xs" style={{ color: tokens["colors.textMuted"] }}>{item.description}</p>}
                {item.scopes && (
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {item.scopes.map((scope) => (
                      <span
                        key={scope}
                        className="rounded border px-2 py-0.5 font-mono text-xs"
                        style={{ borderColor: inputStyle.borderColor, color: tokens["colors.textMuted"] }}
                      >
                        {scope}
                      </span>
                    ))}
                  </div>
                )}
              </div>
              {item.actionLabel && (
                <button
                  type="button"
                  aria-label={item.actionLabel}
                  className="flex size-8 shrink-0 items-center justify-center rounded-md border"
                  style={{
                    borderColor: secondaryButtonStyle.borderColor,
                    backgroundColor: secondaryButtonStyle.backgroundColor,
                    color: secondaryButtonStyle.color,
                  }}
                >
                  <Trash2 className="size-3.5" aria-hidden="true" />
                </button>
              )}
            </div>
          </div>
        ))}
      </div>
    )
  }

  return null
}
