import type { ReactNode } from "react"
import { ChevronDown, Eye, Hash, Lock, Mail, Phone, Trash2, type LucideIcon } from "lucide-react"
import {
  Alert,
  AlertDescription,
  Button,
  Checkbox,
  Input,
  Label,
  LayeredShield,
  cn,
} from "@maintainerd/maintainerd-ui"
import { themeValues, type SavedTheme } from "@maintainerd/auth-platform/theme/theme"
import { PreviewFrame } from "@/components/theme/PreviewFrame"
import { ThemeScope } from "@/components/theme/ThemeScope"
import type { AuthUiTemplate, AuthUiTemplatePresentation } from "@/lib/branding/authUiTemplates"
import type { LoginPageElement, LoginPagePreview } from "@/lib/branding/loginPageContent"
import { resolveBrandingLogoUrl } from "@/utils/branding"
import { BrandPreviewLockup, LoginVisualPanel, type PreviewBrand } from "./LoginVisualPanel"

export type SignInPreviewProps = {
  theme: SavedTheme
  brand: PreviewBrand
  template: AuthUiTemplate
  page: LoginPagePreview
  presentation: AuthUiTemplatePresentation
  /** What a screen reader says in place of the picture. */
  label: string
  isPhone?: boolean
}

/** The sign-in page with a theme on it, drawn with the components it is made of. */
export function SignInPreview({ theme, brand, template, page, presentation, label, isPhone }: SignInPreviewProps) {
  return (
    <PreviewFrame width={isPhone ? 390 : 1120} height={isPhone ? 760 : 780} role="img" aria-label={label} className={cn(isPhone && "mx-auto max-w-[390px]")}>
      <ThemeScope theme={theme} inert data-auth-identity-shell className="flex">
        {isPhone ? (
          <PhonePage brand={brand} page={page} presentation={presentation} />
        ) : (
          <DesktopPage theme={theme} brand={brand} template={template} page={page} presentation={presentation} />
        )}
      </ThemeScope>
    </PreviewFrame>
  )
}

function DesktopPage({ theme, brand, template, page, presentation }: Pick<SignInPreviewProps, "theme" | "brand" | "template" | "page" | "presentation">) {
  const visual = <LoginVisualPanel branding={brand} template={template} tokens={themeValues(theme)} presentation={presentation} />
  const lockup = <BrandPreviewLockup branding={brand} logoDetail={presentation.logoDetail} centered />
  const card = (logo?: ReactNode) => (
    <div data-auth-identity-card className="w-full space-y-6 rounded-lg border p-7">
      {logo}
      <PageContent page={page} />
    </div>
  )

  if (template.previewVariant === "split-showcase") {
    return (
      <div className="grid flex-1 grid-cols-2">
        {visual}
        <div className="flex items-center justify-center p-10"><div className="w-full max-w-md">{card()}</div></div>
      </div>
    )
  }
  if (template.previewVariant === "editorial-cover") {
    return (
      <div className="grid flex-1 grid-cols-2">
        <div className="flex flex-col p-10">
          <BrandPreviewLockup branding={brand} logoDetail={presentation.logoDetail} />
          <div className="flex flex-1 items-center justify-center"><div className="w-full max-w-md">{card()}</div></div>
        </div>
        {visual}
      </div>
    )
  }
  if (template.previewVariant === "stepper-flow") {
    return (
      <div className="flex flex-1 items-center justify-center p-10">
        <div data-auth-identity-card className="grid min-h-[520px] w-full max-w-4xl grid-cols-2 overflow-hidden rounded-lg border">
          <div className="flex flex-col justify-center gap-6 p-8">
            {lockup}
            <PageContent page={page} />
          </div>
          {visual}
        </div>
      </div>
    )
  }
  const isAbove = presentation.logoPlacement === "above-form"
  return (
    <div className="flex flex-1 flex-col items-center justify-center p-6">
      <div className="w-full max-w-md space-y-4">
        {isAbove && lockup}
        {card(isAbove ? undefined : lockup)}
      </div>
    </div>
  )
}

/** On a phone every layout is the same: a band with the picture, and the form under it without a card. */
function PhonePage({ brand, page, presentation }: Pick<SignInPreviewProps, "brand" | "page" | "presentation">) {
  const image = presentation.splitShowcaseVisualStyle === "image" ? resolveBrandingLogoUrl(presentation.splitShowcaseImageUrl) : null
  const hasBand = Boolean(image) || (presentation.splitShowcaseVisualStyle === "layered-shield" && !brand.logoUrl)
  return (
    <div className="flex w-full flex-col">
      {hasBand && (
        <div className="relative h-[200px] shrink-0 overflow-hidden px-6 py-5.5 text-white">
          {image ? (
            <>
              <img src={image} alt="" className="absolute inset-0 size-full object-cover" />
              <div className="absolute inset-0 bg-ink/40" />
            </>
          ) : (
            <LayeredShield side="band" />
          )}
          <div className="relative"><BrandPreviewLockup branding={brand} logoDetail={presentation.logoDetail} onDark /></div>
        </div>
      )}
      <div className="space-y-6 px-6 py-8">
        {!hasBand && <BrandPreviewLockup branding={brand} logoDetail={presentation.logoDetail} />}
        <PageContent page={page} isLeft />
      </div>
    </div>
  )
}

function PageContent({ page, isLeft }: { page: LoginPagePreview; isLeft?: boolean }) {
  return (
    <>
      <div className={cn("space-y-1", !isLeft && "text-center")}>
        <p className={cn("font-semibold tracking-tight", isLeft ? "text-[1.75rem]/[1.25]" : "text-2xl")}>{page.title}</p>
        <p className="text-sm text-muted-foreground">{page.subtitle}</p>
      </div>
      <div className="space-y-4">
        {page.elements.map((element, index) => <PageElement key={`${element.type}-${index}`} element={element} />)}
      </div>
    </>
  )
}

const FIELD_ICONS: Partial<Record<string, LucideIcon>> = { password: Lock, email: Mail, tel: Phone, code: Hash }

function Field({ label, value, action, kind, end: End }: { label: string; value?: string; action?: string; kind?: string; end?: LucideIcon }) {
  const Icon = kind ? FIELD_ICONS[kind] : undefined
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <Label>{label}</Label>
        {action && <span className="text-xs font-medium text-primary">{action}</span>}
      </div>
      <div className="relative">
        {Icon && <Icon aria-hidden className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />}
        <Input readOnly tabIndex={-1} value={value ?? ""} className={cn(Icon && "pl-9!", End && "pr-9!")} />
        {End && <End aria-hidden className="absolute right-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />}
      </div>
    </div>
  )
}

function PageElement({ element }: { element: LoginPageElement }) {
  switch (element.type) {
    case "field":
      return <Field label={element.label} value={element.value} action={element.labelAction} kind={element.kind} end={element.kind === "password" ? Eye : undefined} />
    case "readonly":
      return <Field label={element.label} value={element.value} />
    case "select":
      return <Field label={element.label} value={element.value} end={ChevronDown} />
    case "button":
      return <Button type="button" variant={!element.variant || element.variant === "primary" ? "default" : element.variant} className="w-full">{element.label}</Button>
    case "link":
      return (
        <p className="text-center text-sm text-muted-foreground">
          {element.prefix} <span className="font-medium text-primary">{element.label}</span>
        </p>
      )
    case "divider":
      return (
        <div className="flex items-center gap-3 text-xs text-muted-foreground">
          <span className="h-px flex-1 bg-border" />
          {element.label}
          <span className="h-px flex-1 bg-border" />
        </div>
      )
    case "checkbox":
      return (
        <div className="flex items-start gap-2.5 text-sm">
          <Checkbox tabIndex={-1} className="mt-0.5" />
          {element.label}
        </div>
      )
    case "alert":
      return (
        <Alert variant={element.tone === "error" ? "destructive" : "default"}>
          <AlertDescription>{element.text}</AlertDescription>
        </Alert>
      )
    case "section":
      return (
        <div className="rounded-md border p-3">
          <p className="text-sm font-medium">{element.title}</p>
          {element.description && <p className="mt-1 text-xs text-muted-foreground">{element.description}</p>}
        </div>
      )
    case "scope-list":
      return (
        <div className="grid gap-2">
          {element.items.map((item) => <div key={item} className="rounded-md border px-3 py-2 font-mono text-xs">{item}</div>)}
        </div>
      )
    case "tile-list":
      return (
        <div className={cn("grid gap-2", element.columns !== 1 && "grid-cols-2")}>
          {element.items.map((item) => (
            <div key={item.title} className="flex items-start justify-between gap-3 rounded-md border p-3 text-xs">
              <div className="min-w-0">
                <p className="font-medium">{item.title}</p>
                {item.description && <p className="text-muted-foreground">{item.description}</p>}
                {item.scopes && (
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {item.scopes.map((scope) => <span key={scope} className="rounded border px-2 py-0.5 font-mono text-muted-foreground">{scope}</span>)}
                  </div>
                )}
              </div>
              {item.actionLabel && <span className="flex size-8 shrink-0 items-center justify-center rounded-md border"><Trash2 aria-hidden className="size-3.5" /></span>}
            </div>
          ))}
        </div>
      )
  }
}
