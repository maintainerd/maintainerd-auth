import i18n from "@/i18n"
import type { BrandingLayout } from "@/services/api/branding/types"

export const AUTH_UI_TEMPLATE_IDS = [
  "centered-card",
  "split-showcase",
  "stepper-flow",
  "editorial-cover",
] as const

export type AuthUiTemplateId = typeof AUTH_UI_TEMPLATE_IDS[number]

export const LOGIN_FORM_LOGO_PLACEMENTS = [
  { value: "inside-form", get label() { return i18n.t("branding.templateCatalog.logoPlacements.insideForm") } },
  { value: "above-form", get label() { return i18n.t("branding.templateCatalog.logoPlacements.aboveForm") } },
] as const

export type LoginFormLogoPlacement = typeof LOGIN_FORM_LOGO_PLACEMENTS[number]["value"]

export const SPLIT_SHOWCASE_VISUAL_STYLES = [
  { value: "default", get label() { return i18n.t("branding.templateCatalog.visualStyles.default") } },
  { value: "layered-shield", get label() { return i18n.t("branding.templateCatalog.visualStyles.layeredShield") } },
  { value: "identity-mesh", get label() { return i18n.t("branding.templateCatalog.visualStyles.identityMesh") } },
  { value: "access-grid", get label() { return i18n.t("branding.templateCatalog.visualStyles.accessGrid") } },
  { value: "security-radar", get label() { return i18n.t("branding.templateCatalog.visualStyles.securityRadar") } },
  { value: "trust-circuit", get label() { return i18n.t("branding.templateCatalog.visualStyles.trustCircuit") } },
  { value: "audit-trail", get label() { return i18n.t("branding.templateCatalog.visualStyles.auditTrail") } },
  { value: "session-orbit", get label() { return i18n.t("branding.templateCatalog.visualStyles.sessionOrbit") } },
  { value: "image", get label() { return i18n.t("branding.templateCatalog.visualStyles.image") } },
] as const

export type SplitShowcaseVisualStyle = typeof SPLIT_SHOWCASE_VISUAL_STYLES[number]["value"]

export type AuthUiTemplatePresentation = {
  logoPlacement: LoginFormLogoPlacement
  logoDetail: string
  splitShowcaseVisualStyle: SplitShowcaseVisualStyle
  splitShowcaseTitle: string
  splitShowcaseSubtitle: string
  splitShowcaseImageUrl: string
}

export const DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION: AuthUiTemplatePresentation = {
  // Brand above the card, so the logo reads as the page's identity rather than
  // as a row inside the form. Kept in step with the backend seeder default.
  logoPlacement: "above-form",
  logoDetail: "Open-source Cloud Platform",
  splitShowcaseVisualStyle: "layered-shield",
  splitShowcaseTitle: "Secure access for your workspace",
  splitShowcaseSubtitle: "Sign in with the protections, policies, and identity controls your team expects.",
  splitShowcaseImageUrl: "",
}

export interface AuthUiTemplate {
  id: AuthUiTemplateId
  readonly label: string
  readonly summary: string
  layout: BrandingLayout
  previewVariant: AuthUiTemplateId
  readonly bestFor: string
  readonly flowTreatment: string
  readonly features: string[]
}

export const DEFAULT_AUTH_UI_TEMPLATE_ID: AuthUiTemplateId = "centered-card"

// Copy is read through getters, so it follows the current language (UIX-018).
export const AUTH_UI_TEMPLATES: AuthUiTemplate[] = [
  {
    id: "centered-card",
    get label() { return i18n.t("branding.templateCatalog.templates.centeredCard.label") },
    get summary() { return i18n.t("branding.templateCatalog.templates.centeredCard.summary") },
    layout: "centered",
    previewVariant: "centered-card",
    get bestFor() { return i18n.t("branding.templateCatalog.templates.centeredCard.bestFor") },
    get flowTreatment() { return i18n.t("branding.templateCatalog.templates.centeredCard.flowTreatment") },
    get features() { return (["login", "registration", "mfa", "recovery", "linkAccount"] as const).map((feature) => i18n.t(`branding.templateCatalog.features.${feature}`)) },
  },
  {
    id: "split-showcase",
    get label() { return i18n.t("branding.templateCatalog.templates.splitShowcase.label") },
    get summary() { return i18n.t("branding.templateCatalog.templates.splitShowcase.summary") },
    layout: "split",
    previewVariant: "split-showcase",
    get bestFor() { return i18n.t("branding.templateCatalog.templates.splitShowcase.bestFor") },
    get flowTreatment() { return i18n.t("branding.templateCatalog.templates.splitShowcase.flowTreatment") },
    get features() { return (["login", "registration", "mfa", "invites", "legalLinks"] as const).map((feature) => i18n.t(`branding.templateCatalog.features.${feature}`)) },
  },
  {
    id: "stepper-flow",
    get label() { return i18n.t("branding.templateCatalog.templates.stepperFlow.label") },
    get summary() { return i18n.t("branding.templateCatalog.templates.stepperFlow.summary") },
    layout: "full_page",
    previewVariant: "stepper-flow",
    get bestFor() { return i18n.t("branding.templateCatalog.templates.stepperFlow.bestFor") },
    get flowTreatment() { return i18n.t("branding.templateCatalog.templates.stepperFlow.flowTreatment") },
    get features() { return (["login", "registration", "mfa", "recovery", "invites"] as const).map((feature) => i18n.t(`branding.templateCatalog.features.${feature}`)) },
  },
  {
    id: "editorial-cover",
    get label() { return i18n.t("branding.templateCatalog.templates.editorialCover.label") },
    get summary() { return i18n.t("branding.templateCatalog.templates.editorialCover.summary") },
    layout: "split",
    previewVariant: "editorial-cover",
    get bestFor() { return i18n.t("branding.templateCatalog.templates.editorialCover.bestFor") },
    get flowTreatment() { return i18n.t("branding.templateCatalog.templates.editorialCover.flowTreatment") },
    get features() { return (["login", "registration", "socialLogin", "invites", "marketingConsent"] as const).map((feature) => i18n.t(`branding.templateCatalog.features.${feature}`)) },
  },
]

const TEMPLATE_MAP = new Map(AUTH_UI_TEMPLATES.map((template) => [template.id, template]))

export function getAuthUiTemplate(id: unknown): AuthUiTemplate {
  return typeof id === "string" && TEMPLATE_MAP.has(id as AuthUiTemplateId)
    ? TEMPLATE_MAP.get(id as AuthUiTemplateId)!
    : TEMPLATE_MAP.get(DEFAULT_AUTH_UI_TEMPLATE_ID)!
}

export function authUiTemplateIdFromMetadata(
  metadata: Record<string, unknown> | null | undefined,
  fallbackLayout?: BrandingLayout,
): AuthUiTemplateId {
  const value = metadata?.auth_ui_template
  if (typeof value === "string" && TEMPLATE_MAP.has(value as AuthUiTemplateId)) {
    return value as AuthUiTemplateId
  }

  if (fallbackLayout === "split") return "split-showcase"
  if (fallbackLayout === "full_page") return "stepper-flow"
  return DEFAULT_AUTH_UI_TEMPLATE_ID
}

export function authUiTemplateOptions() {
  return AUTH_UI_TEMPLATES.map((template) => ({
    value: template.id,
    label: template.label,
  }))
}

export function authUiTemplatePresentationFromMetadata(
  metadata: Record<string, unknown> | null | undefined,
): AuthUiTemplatePresentation {
  const rawLogoPlacement = metadata?.login_form_logo_placement
  const rawLogoDetail = metadata?.login_form_logo_detail
  const rawVisualStyle = metadata?.split_showcase_visual_style
  const rawSplitTitle = metadata?.split_showcase_panel_title
  const rawSplitSubtitle = metadata?.split_showcase_panel_subtitle
  const rawSplitImageUrl = metadata?.split_showcase_image_url

  return {
    logoPlacement: isLoginFormLogoPlacement(rawLogoPlacement)
      ? rawLogoPlacement
      : DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION.logoPlacement,
    logoDetail: typeof rawLogoDetail === 'string'
      ? rawLogoDetail.trim()
      : DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION.logoDetail,
    splitShowcaseVisualStyle: isSplitShowcaseVisualStyle(rawVisualStyle)
      ? rawVisualStyle
      : DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION.splitShowcaseVisualStyle,
    splitShowcaseTitle: readString(rawSplitTitle) ?? DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION.splitShowcaseTitle,
    splitShowcaseSubtitle: readString(rawSplitSubtitle) ?? DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION.splitShowcaseSubtitle,
    splitShowcaseImageUrl: readString(rawSplitImageUrl) ?? DEFAULT_AUTH_UI_TEMPLATE_PRESENTATION.splitShowcaseImageUrl,
  }
}

export function authUiTemplatePresentationMetadata(
  currentMetadata: Record<string, unknown> | null | undefined,
  presentation: AuthUiTemplatePresentation,
): Record<string, unknown> {
  const metadata = { ...(currentMetadata ?? {}) }
  delete metadata.login_form_card_shadow

  return {
    ...metadata,
    login_form_logo_placement: presentation.logoPlacement,
    login_form_logo_detail: presentation.logoDetail.trim(),
    split_showcase_visual_style: presentation.splitShowcaseVisualStyle,
    split_showcase_panel_title: presentation.splitShowcaseTitle.trim(),
    split_showcase_panel_subtitle: presentation.splitShowcaseSubtitle.trim(),
    split_showcase_image_url: presentation.splitShowcaseImageUrl.trim(),
  }
}

function isLoginFormLogoPlacement(value: unknown): value is LoginFormLogoPlacement {
  return LOGIN_FORM_LOGO_PLACEMENTS.some((option) => option.value === value)
}

function isSplitShowcaseVisualStyle(value: unknown): value is SplitShowcaseVisualStyle {
  return SPLIT_SHOWCASE_VISUAL_STYLES.some((option) => option.value === value)
}

function readString(value: unknown) {
  return typeof value === "string" && value.trim() ? value.trim() : undefined
}
