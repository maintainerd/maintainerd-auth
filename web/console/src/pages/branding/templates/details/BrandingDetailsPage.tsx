import { brandDetail, brandLabel } from "@maintainerd/auth-platform/lib/brandNames"
import { useParams, useNavigate, useSearchParams, useLocation } from "react-router-dom"
import type { ParseKeys } from "i18next"
import { useTranslation } from "react-i18next"
import {
  LayoutTemplate,
  Palette,
  Users,
} from "lucide-react"
import {
  Card,
  CardContent,
  CardHeader,
  TabsContent,
  TabsList,
  TabsTrigger,
  ListSkeleton,
} from "@maintainerd/maintainerd-ui"
import { THEME_SECTIONS } from "@maintainerd/auth-platform/theme/settings"
import { changedSettings, themeMode, themeValues, savedThemeFromMetadata } from "@maintainerd/auth-platform/theme/theme"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useBranding } from "@/hooks/useBranding"
import { EMPTY_VALUE } from "@/lib/format"
import { useClients } from "@/hooks/useClients"
import { loginPagePreviewsFromMetadata } from "@/lib/branding/loginPageContent"
import { ConsolePreview } from "../form/BrandingPreview"
import { SignInPreview } from "../form/SignInPreview"
import { BrandingHeader } from "./components/BrandingHeader"
import type { Branding } from "@/services/api/branding/types"
import {
  authUiTemplateIdFromMetadata,
  authUiTemplatePresentationFromMetadata,
  getAuthUiTemplate,
} from "@/lib/branding/authUiTemplates"
import { settingLabelKey } from "@/components/theme/settingLabel"
import { brandImage, resolveBrandingLogoUrl } from "@/utils/branding"
import { BRANDING_THEMES_LIST_URL } from "../brandingNavigation"

const TABS = [
  { value: "overview", labelKey: "branding.themes.details.tabs.overview", icon: LayoutTemplate },
  { value: "theme", labelKey: "branding.themes.details.tabs.theme", icon: Palette },
  { value: "clients", labelKey: "branding.themes.details.tabs.clients", icon: Users },
] as const

type BrandingDetailsTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set(TABS.map((tab) => tab.value))

function isBrandingDetailsTab(tab: string): tab is BrandingDetailsTab {
  return TAB_VALUES.has(tab as BrandingDetailsTab)
}

export default function BrandingDetailsPage() {
  const { t } = useTranslation()
  const { brandingId } = useParams<{ brandingId: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const [searchParams, setSearchParams] = useSearchParams()
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? BRANDING_THEMES_LIST_URL
  const backLabel = navState?.backLabel ?? t("branding.themes.backToList")

  const requestedTab = searchParams.get("tab") || ""
  const normalizedRequestedTab =
    requestedTab === "ui-templates" || requestedTab === "login-templates" || requestedTab === "details"
      ? "overview"
      : requestedTab
  const activeTab: BrandingDetailsTab = isBrandingDetailsTab(normalizedRequestedTab)
    ? normalizedRequestedTab
    : "overview"
  const handleTabChange = (tab: string) => setSearchParams({ tab })

  const { data: branding, isLoading, isError, error } = useBranding(brandingId)

  return (
    <DetailLayout
      backLabel={backLabel}
      onBack={() => navigate(backTo)}
      isLoading={isLoading}
      error={error}
      isError={isError || !branding}
      notFoundTitle={t("branding.themes.details.notFoundTitle")}
      notFoundDescription={t("branding.themes.details.notFoundDescription")}
    >
      {branding && (
        <>
          <BrandingHeader branding={branding} brandingId={brandingId!} />

          <DetailTabs value={activeTab} onValueChange={handleTabChange}>
            <TabsList>
              {TABS.map(({ value, labelKey, icon: Icon }) => (
                <TabsTrigger key={value} value={value} className="gap-2">
                  <Icon className="size-4" />
                  {t(labelKey)}
                </TabsTrigger>
              ))}
            </TabsList>

            <TabsContent value="overview">
              <OverviewTab branding={branding} />
            </TabsContent>
            <TabsContent value="theme">
              <ThemeTab branding={branding} />
            </TabsContent>
            <TabsContent value="clients">
              <ClientsTab brandingId={branding.branding_id} />
            </TabsContent>
          </DetailTabs>
        </>
      )}
    </DetailLayout>
  )
}

function OverviewTab({ branding }: { branding: Branding }) {
  return (
    <div className="space-y-6">
      <LookSection branding={branding} />
      <BrandAssetsLinksSection branding={branding} />
      <SelectedLoginTemplateSection branding={branding} />
    </div>
  )
}

function SelectedLoginTemplateSection({ branding }: { branding: Branding }) {
  const selectedTemplateId = authUiTemplateIdFromMetadata(branding.metadata, branding.layout)
  const { t } = useTranslation()
  const selectedTemplate = getAuthUiTemplate(selectedTemplateId)

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">{t("branding.themes.details.loginTemplate.title")}</CardTitle>
        <p className="text-sm text-muted-foreground">
          {t("branding.themes.details.loginTemplate.description")}
        </p>
      </CardHeader>
      <CardContent>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
          <div className="min-w-0 space-y-1">
            <h3 className="text-base font-semibold">{selectedTemplate.label}</h3>
            <p className="text-sm text-muted-foreground">{selectedTemplate.summary}</p>
          </div>
          <span className="w-fit shrink-0 rounded-md border bg-muted px-2 py-1 text-xs font-medium text-muted-foreground">
            {selectedTemplate.layout.replace("_", " ")}
          </span>
        </div>
      </CardContent>
    </Card>
  )
}

/** The colours most of the app is made of. */
const PALETTE = ["colors.primary", "colors.topPanelBackground", "colors.sidePanelBackground", "colors.appBackground", "colors.cardBackground", "colors.textPrimary", "colors.textMuted", "colors.border"]
/** Each setting with the key of the part it belongs to. */
const SETTINGS = THEME_SECTIONS.flatMap((section) =>
  section.groups.flatMap((group) => group.settings.map((setting) => ({
    ...setting,
    part: (group.id === "colors" ? `branding.themes.look.sections.${section.id}.title` : `branding.themes.look.groups.${group.id}`) as ParseKeys,
  }))),
)

function LookSection({ branding }: { branding: Branding }) {
  const { t } = useTranslation()
  const theme = savedThemeFromMetadata(branding.metadata)
  const values = themeValues(theme)
  const savedPresentation = authUiTemplatePresentationFromMetadata(branding.metadata)
  const presentation = {
    ...savedPresentation,
    logoDetail: brandDetail(savedPresentation.logoDetail, branding.company_name),
  }
  const logos = { logoUrl: branding.logo_url, logoDarkUrl: brandImage(branding, "logo_dark_url") }
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">{t("branding.themes.details.look.title")}</CardTitle>
        <p className="text-sm text-muted-foreground">{t("branding.themes.details.look.description")}</p>
      </CardHeader>
      <CardContent className="space-y-5">
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <figure className="space-y-2">
            <SignInPreview
              theme={theme}
              brand={{ ...logos, logoLabel: brandLabel(branding.identity_logo_label, branding.company_name), showLogoLabel: branding.identity_show_logo_label ?? true }}
              template={getAuthUiTemplate(authUiTemplateIdFromMetadata(branding.metadata, branding.layout))}
              page={loginPagePreviewsFromMetadata(branding.metadata)[0]}
              presentation={presentation}
              label={t("branding.themes.preview.signInLabel")}
            />
            <figcaption className="text-xs text-muted-foreground">{t("branding.themes.preview.signIn")}</figcaption>
          </figure>
          <figure className="space-y-2">
            <ConsolePreview theme={theme} brand={{ ...logos, logoLabel: brandLabel(branding.logo_label, branding.company_name), logoDetail: branding.logo_detail, showLogoLabel: branding.show_logo_label ?? true }} />
            <figcaption className="text-xs text-muted-foreground">{t("branding.themes.preview.console")}</figcaption>
          </figure>
        </div>
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-4 xl:grid-cols-8">
          {PALETTE.map((id) => (
            <li key={id} className="min-w-0">
              <span aria-hidden className="block h-9 rounded-md border" style={{ backgroundColor: values[id] }} />
              <span className="mt-1.5 block truncate text-xs font-medium">{t(id.startsWith("colors.topPanel") || id.startsWith("colors.sidePanel") ? settingOf(id).part : settingLabelKey(id))}</span>
              <span className="block truncate font-mono text-[11px] text-muted-foreground">{values[id]}</span>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}

const settingOf = (id: string) => SETTINGS.find((setting) => setting.id === id)!

/** Settings such as "Background" that only say something with the part they belong to. */
const belongsToPart = (id: string) => id.startsWith("components.") || id.includes("Panel")

function SettingSwatch({ id, value }: { id: string; value: string }) {
  const { t } = useTranslation()
  const { kind, part } = settingOf(id)
  return (
    <div className="flex items-center gap-3">
      {kind === "color" && <span className="size-10 shrink-0 rounded-lg border" style={{ backgroundColor: value }} aria-hidden />}
      <div className="min-w-0">
        <p className="truncate text-sm font-medium">{belongsToPart(id) ? `${t(part)}: ${t(settingLabelKey(id))}` : t(settingLabelKey(id))}</p>
        <p className="truncate font-mono text-xs text-muted-foreground">{value}</p>
      </div>
    </div>
  )
}

function ThemeTab({ branding }: { branding: Branding }) {
  const { t } = useTranslation()
  const theme = savedThemeFromMetadata(branding.metadata)
  const values = themeValues(theme)
  const changed = changedSettings(values, themeMode(theme))
  const colors = SETTINGS.filter(({ kind }) => kind === "color")

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t("branding.themes.details.theme.changedTitle")}</CardTitle>
          <p className="text-sm text-muted-foreground">
            {t(changed.length > 0 ? "branding.themes.details.theme.changedDescription" : "branding.themes.details.theme.unchanged")}
          </p>
        </CardHeader>
        {changed.length > 0 && (
          <CardContent className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {changed.map((id) => <SettingSwatch key={id} id={id} value={values[id]} />)}
          </CardContent>
        )}
      </Card>
      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t("branding.themes.details.theme.title")}</CardTitle>
          <p className="text-sm text-muted-foreground">{t("branding.themes.details.theme.description")}</p>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {colors.map(({ id }) => <SettingSwatch key={id} id={id} value={values[id]} />)}
          </div>
          <div className="border-t pt-4">
            <p className="text-xs font-medium text-muted-foreground">{t("branding.themes.details.theme.fontFamily")}</p>
            <p className="mt-1 text-sm" style={{ fontFamily: values["font.family"] }}>{values["font.family"]}</p>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}

function BrandAssetsLinksSection({ branding }: { branding: Branding }) {
  const { t } = useTranslation()
  const yesNo = (value: boolean) => (value ? t("branding.themes.details.assets.yes") : t("branding.themes.details.assets.no"))
  const links: { key: string; label: string; value: string; isUrl?: boolean }[] = [
    { key: "companyName", label: t("branding.themes.details.assets.companyName"), value: branding.company_name },
    { key: "logoLabel", label: t("branding.themes.details.assets.logoLabel"), value: branding.logo_label },
    { key: "logoDetail", label: t("branding.themes.details.assets.logoDetail"), value: branding.logo_detail },
    {
      key: "showLogoLabel",
      label: t("branding.themes.details.assets.showLogoLabel"),
      value: yesNo(branding.show_logo_label ?? true),
    },
    { key: "identityLogoLabel", label: t("branding.themes.details.assets.identityLogoLabel"), value: branding.identity_logo_label },
    {
      key: "identityShowLogoLabel",
      label: t("branding.themes.details.assets.identityShowLogoLabel"),
      value: yesNo(branding.identity_show_logo_label ?? true),
    },
    { key: "logoUrl", label: t("branding.themes.details.assets.logoUrl"), value: branding.logo_url, isUrl: true },
    { key: "faviconUrl", label: t("branding.themes.details.assets.faviconUrl"), value: branding.favicon_url, isUrl: true },
    { key: "supportUrl", label: t("branding.themes.details.assets.supportUrl"), value: branding.support_url, isUrl: true },
    { key: "privacyPolicyUrl", label: t("branding.themes.details.assets.privacyPolicyUrl"), value: branding.privacy_policy_url, isUrl: true },
    { key: "termsOfServiceUrl", label: t("branding.themes.details.assets.termsOfServiceUrl"), value: branding.terms_of_service_url, isUrl: true },
  ]

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">{t("branding.themes.details.assets.title")}</CardTitle>
        <p className="text-sm text-muted-foreground">
          {t("branding.themes.details.assets.description")}
        </p>
      </CardHeader>
      <CardContent className="divide-y">
        {links.map((item) => {
          const isUrl = !!item.isUrl && !!item.value
          return (
            <div
              key={item.key}
              className="grid grid-cols-1 gap-1 py-3 sm:grid-cols-[220px_1fr] sm:items-center"
            >
              <span className="text-xs font-medium text-muted-foreground">
                {item.label}
              </span>
              {isUrl ? (
                <a
                  href={resolveBrandingLogoUrl(item.value) ?? item.value}
                  target="_blank"
                  rel="noreferrer"
                  className="truncate text-sm text-primary hover:underline"
                >
                  {item.value.startsWith("/public/branding/") ? t("branding.themes.details.assets.uploaded") : item.value}
                </a>
              ) : (
                <span className="truncate text-sm">{item.value || EMPTY_VALUE}</span>
              )}
            </div>
          )
        })}
      </CardContent>
    </Card>
  )
}

function ClientsTab({ brandingId }: { brandingId: string }) {
  const { t } = useTranslation()
  const { data: clientsData, isLoading } = useClients({ limit: 200 })

  const matchingClients = (clientsData?.rows ?? []).filter(
    (c) => c.branding_id === brandingId
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">{t("branding.themes.details.clients.title")}</CardTitle>
        <p className="text-sm text-muted-foreground">
          {matchingClients.length > 0
            ? t("branding.themes.details.clients.count", { count: matchingClients.length })
            : t("branding.themes.details.clients.none")}
        </p>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <ListSkeleton rows={2} label={t("branding.themes.details.clients.loading")} />
        ) : matchingClients.length === 0 ? (
          <div className="py-6 text-center space-y-2">
            <p className="text-sm text-muted-foreground">
              {t("branding.themes.details.clients.fallback")}
            </p>
            <p className="text-xs text-muted-foreground">
              {t("branding.themes.details.clients.deleteNoticeEmpty")}
            </p>
          </div>
        ) : (
          <div className="space-y-3">
            <ul className="divide-y">
              {matchingClients.map((client) => (
                <li key={client.client_id} className="py-2">
                  <span className="text-sm font-medium">{client.name}</span>
                  <span className="ml-2 font-mono text-xs text-muted-foreground">
                    {client.client_id}
                  </span>
                </li>
              ))}
            </ul>
            <p className="text-xs text-muted-foreground">
              {t("branding.themes.details.clients.deleteNotice")}
            </p>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
