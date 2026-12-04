import type { CSSProperties, ReactNode } from "react"
import {
  ChevronDown,
  ChevronsUpDown,
  HelpCircle,
  KeyRound,
  LayoutDashboard,
  Menu,
  Palette,
  Plus,
  Search,
  Shield,
  Users,
} from "lucide-react"
import { resolveBrandingLogoUrl } from "@/utils/branding"
import type { AuthUiTemplatePresentation, AuthUiTemplate } from "@/lib/branding/authUiTemplates"
import type { LoginPagePreview } from "@/lib/branding/loginPageContent"
import { TablePreview, IconContainersPreview } from "./ComponentPreviews"
import { LoginTemplateThemePreview } from "./LoginTemplatePreview"
import { styleForComponent, componentValue, type TopPanelPreviewBranding } from "./previewStyles"

export function ThemeSectionPreview({
  sectionId,
  tokens,
  previewBranding,
  loginPreviewBranding,
  selectedTemplate,
  selectedLoginPage,
  loginTemplatePresentation,
}: {
  sectionId: string
  tokens: Record<string, string>
  previewBranding: TopPanelPreviewBranding
  loginPreviewBranding: TopPanelPreviewBranding
  selectedTemplate: AuthUiTemplate
  selectedLoginPage: LoginPagePreview
  loginTemplatePresentation: AuthUiTemplatePresentation
}) {
  if (sectionId === "top-panel") return <TopPanelPreview tokens={tokens} branding={previewBranding} />
  if (sectionId === "login-template") return <LoginTemplateThemePreview tokens={tokens} branding={loginPreviewBranding} template={selectedTemplate} page={selectedLoginPage} presentation={loginTemplatePresentation} />
  if (sectionId === "side-panel") return <SidePanelPreview tokens={tokens} />
  if (sectionId === "icon-containers") return <IconContainersPreview tokens={tokens} />
  if (sectionId === "table") return <TablePreview tokens={tokens} />
  return <CorePalettePreview tokens={tokens} />
}

function CorePalettePreview({ tokens }: { tokens: Record<string, string> }) {
  const palette = [
    ["Primary", tokens["colors.primary"]],
    ["Secondary", tokens["colors.secondary"]],
    ["Accent", tokens["colors.accent"]],
    ["App", tokens["colors.appBackground"]],
    ["Top", tokens["colors.topPanelBackground"]],
    ["Side", tokens["colors.sidePanelBackground"]],
    ["Card", tokens["colors.cardBackground"]],
    ["Border", tokens["colors.border"]],
  ]

  return (
    <div
      className="space-y-4 rounded-md border p-4"
      style={{
        backgroundColor: tokens["colors.appBackground"],
        borderColor: tokens["colors.border"],
        color: tokens["colors.textPrimary"],
        fontFamily: tokens["font.family"],
      }}
    >
      <div
        className="rounded-md border p-4"
        style={{
          backgroundColor: tokens["colors.cardBackground"],
          borderColor: tokens["colors.border"],
        }}
      >
        <p className="text-sm font-semibold">Maintainerd-Auth</p>
        <p className="mt-1 text-xs" style={{ color: tokens["colors.textMuted"] }}>
          Tenant administration console
        </p>
      </div>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        {palette.map(([label, color]) => (
          <div key={label} className="overflow-hidden rounded-md border" style={{ borderColor: tokens["colors.border"] }}>
            <div className="h-12" style={{ backgroundColor: color }} />
            <div className="bg-card px-2 py-1.5 text-[11px] font-medium">{label}</div>
          </div>
        ))}
      </div>
    </div>
  )
}

function TopPanelPreview({
  tokens,
  branding,
}: {
  tokens: Record<string, string>
  branding: TopPanelPreviewBranding
}) {
  const topPanelStyle: CSSProperties = {
    backgroundColor: tokens["colors.topPanelBackground"],
    borderColor: tokens["colors.topPanelBorder"],
    color: tokens["colors.topPanelText"],
    fontFamily: tokens["font.family"],
  }
  const topControlStyle = styleForComponent(tokens, "topPanelControl")
  const topDropdownStyle = styleForComponent(tokens, "topPanelDropdownTrigger")
  const topSearchStyle = styleForComponent(tokens, "topPanelSearchTrigger")
  const topProfileStyle = styleForComponent(tokens, "topPanelProfileTrigger")
  const topCreateStyle = styleForComponent(tokens, "topPanelCreateButton")
  const logoSrc = resolveBrandingLogoUrl(branding.logoUrl) ?? "/logo.png"
  const logoLabel = branding.logoLabel || "Maintainerd-Auth"

  return (
    <div className="overflow-x-auto rounded-md border" style={{ borderColor: tokens["colors.topPanelBorder"] }}>
      <div className="flex h-14 min-w-[760px] items-center gap-3 border-b px-4" style={topPanelStyle}>
        <span className="flex size-10 items-center justify-center" style={topControlStyle}>
          <Menu className="size-4" />
        </span>
        <img src={logoSrc} alt={logoLabel} className="h-7 w-auto shrink-0 object-contain" />
        {branding.showLogoLabel && (
          <span className="min-w-0">
            <span className={`block truncate font-semibold leading-none ${branding.logoDetail ? "text-sm" : "text-lg"}`} style={{ color: tokens["colors.topPanelText"] }}>
              {logoLabel}
            </span>
            {branding.logoDetail && (
              <span className="mt-1 block truncate text-[11px] leading-none opacity-75" style={{ color: tokens["colors.topPanelText"] }}>
                {branding.logoDetail}
              </span>
            )}
          </span>
        )}
        <span className="ml-1 hidden h-10 min-w-32 items-center justify-between gap-2 px-2 text-sm sm:flex" style={topDropdownStyle}>
          <span className="min-w-0 flex-1 truncate text-left font-medium">
            System
          </span>
          <ChevronsUpDown className="size-4 shrink-0 opacity-75" />
        </span>
        <span className="hidden h-10 flex-1 items-center gap-2 px-3 text-sm sm:flex" style={topSearchStyle}>
          <Search className="size-4 shrink-0 opacity-60" />
          <span className="hidden min-w-0 flex-1 truncate text-left font-medium md:inline">
            Search features
          </span>
          <span className="hidden h-5 items-center gap-0.5 rounded border bg-[var(--md-top-search-hover)] px-1.5 font-sans text-[10px] opacity-60 md:inline-flex">
            ⌘K
          </span>
        </span>
        <span className="ml-auto flex h-10 items-center gap-2 px-5 text-sm font-medium" style={topCreateStyle}>
          <Plus className="size-4" />
          Create
          <ChevronDown className="size-4 opacity-80" />
        </span>
        <span className="flex size-10 items-center justify-center" style={topControlStyle}>
          <HelpCircle className="size-5" />
        </span>
        <span className="flex h-10 items-center gap-2 px-2 text-sm" style={topProfileStyle}>
          <span className="flex size-8 items-center justify-center rounded-full text-xs text-white" style={{ backgroundColor: "#334155" }}>
            US
          </span>
          <span className="hidden max-w-28 truncate text-sm font-medium lg:inline">
            User
          </span>
          <ChevronDown className="size-4 opacity-70" />
        </span>
      </div>
      <div className="flex h-14 min-w-[760px] items-center gap-3 px-4" style={topPanelStyle}>
        <span className="flex size-10 items-center justify-center" style={{ ...topControlStyle, backgroundColor: componentValue(tokens, "topPanelControl", "hoverColor") }}>
          <Menu className="size-4" />
        </span>
        <img src={logoSrc} alt="" className="h-7 w-auto shrink-0 object-contain" />
        {branding.showLogoLabel && (
          <span className="min-w-0">
            <span className={`block truncate font-semibold leading-none ${branding.logoDetail ? "text-sm" : "text-lg"}`} style={{ color: tokens["colors.topPanelText"] }}>
              {logoLabel}
            </span>
            {branding.logoDetail && (
              <span className="mt-1 block truncate text-[11px] leading-none opacity-75" style={{ color: tokens["colors.topPanelText"] }}>
                {branding.logoDetail}
              </span>
            )}
          </span>
        )}
        <span className="ml-1 hidden h-10 min-w-32 items-center justify-between gap-2 px-2 text-sm sm:flex" style={{ ...topDropdownStyle, backgroundColor: componentValue(tokens, "topPanelDropdownTrigger", "hoverColor") }}>
          <span className="min-w-0 flex-1 truncate text-left font-medium">
            System
          </span>
          <ChevronsUpDown className="size-4 shrink-0 opacity-75" />
        </span>
        <span className="hidden h-10 flex-1 items-center gap-2 px-3 text-sm sm:flex" style={{ ...topSearchStyle, backgroundColor: componentValue(tokens, "topPanelSearchTrigger", "hoverColor") }}>
          <Search className="size-4 shrink-0 opacity-60" />
          <span className="hidden min-w-0 flex-1 truncate text-left font-medium md:inline">
            Search features
          </span>
          <span className="hidden h-5 items-center gap-0.5 rounded border bg-[var(--md-top-search-hover)] px-1.5 font-sans text-[10px] opacity-60 md:inline-flex">
            ⌘K
          </span>
        </span>
        <span className="ml-auto flex h-10 items-center gap-2 px-5 text-sm font-medium" style={{ ...topCreateStyle, backgroundColor: componentValue(tokens, "topPanelCreateButton", "hoverColor") }}>
          <Plus className="size-4" />
          Create
          <ChevronDown className="size-4 opacity-80" />
        </span>
        <span className="flex size-10 items-center justify-center" style={{ ...topControlStyle, backgroundColor: componentValue(tokens, "topPanelControl", "hoverColor") }}>
          <HelpCircle className="size-5" />
        </span>
        <span className="flex h-10 items-center gap-2 px-2 text-sm" style={{ ...topProfileStyle, backgroundColor: componentValue(tokens, "topPanelProfileTrigger", "hoverColor") }}>
          <span className="flex size-8 items-center justify-center rounded-full text-xs text-white" style={{ backgroundColor: "#334155" }}>
            US
          </span>
          <span className="hidden max-w-28 truncate text-sm font-medium lg:inline">
            User
          </span>
          <ChevronDown className="size-4 opacity-70" />
        </span>
      </div>
    </div>
  )
}

function SidePanelPreview({ tokens }: { tokens: Record<string, string> }) {
  const sidePanelStyle: CSSProperties = {
    backgroundColor: tokens["colors.sidePanelBackground"],
    borderColor: tokens["colors.sidePanelBorder"],
    color: tokens["colors.textPrimary"],
    fontFamily: tokens["font.family"],
  }
  const sideLabelStyle = styleForComponent(tokens, "sidePanelSectionLabel")
  const sideItemStyle = styleForComponent(tokens, "sidePanelItem")
  const sideActiveStyle = styleForComponent(tokens, "sidePanelItemActive")
  const sideSubItemStyle = styleForComponent(tokens, "sidePanelSubItem")
  const sideSubActiveStyle = styleForComponent(tokens, "sidePanelSubItemActive")

  return (
    <aside className="max-w-[17rem] rounded-md border px-3 pb-4 pt-4" style={sidePanelStyle}>
      <div className="space-y-3">
        <div className="space-y-1.5">
          <div className="flex h-7 items-center px-2 text-xs font-semibold" style={sideLabelStyle}>
            Overview
          </div>
          <SidePreviewItem
            icon={<LayoutDashboard className="size-[18px]" />}
            label="Dashboard"
            style={sideItemStyle}
            iconColor={tokens["colors.sidePanelItemIcon"]}
          />
        </div>

        <div className="space-y-1.5">
          <div className="flex h-7 items-center px-2 text-xs font-semibold" style={sideLabelStyle}>
            Identity & Access
          </div>
          <SidePreviewItem
            icon={<Users className="size-[18px]" />}
            label="User Management"
            style={sideActiveStyle}
            iconColor={tokens["colors.sidePanelItemActiveIcon"]}
            chevronColor={tokens["colors.sidePanelChevron"]}
            open
            active
          />
          <div className="space-y-0.5 py-1">
            <div className="flex h-8 items-center px-2 pl-[34px] text-sm font-semibold" style={sideSubActiveStyle}>
              Users
            </div>
            <div className="flex h-8 items-center px-2 pl-[34px] text-sm font-medium" style={sideSubItemStyle}>
              Roles
            </div>
          </div>
          <SidePreviewItem
            icon={<KeyRound className="size-[18px]" />}
            label="Authentication"
            style={sideItemStyle}
            iconColor={tokens["colors.sidePanelItemIcon"]}
            chevronColor={tokens["colors.sidePanelChevron"]}
          />
        </div>

        <div className="space-y-1.5">
          <div className="flex h-7 items-center px-2 text-xs font-semibold" style={sideLabelStyle}>
            Branding
          </div>
          <SidePreviewItem
            icon={<Palette className="size-[18px]" />}
            label="Branding"
            style={sideItemStyle}
            iconColor={tokens["colors.sidePanelItemIcon"]}
          />
          <SidePreviewItem
            icon={<Shield className="size-[18px]" />}
            label="Security"
            style={{
              ...sideItemStyle,
              backgroundColor: componentValue(tokens, "sidePanelItem", "hoverColor"),
              color: tokens["colors.sidePanelItemHoverText"],
            }}
            iconColor={tokens["colors.sidePanelItemIconHover"]}
          />
        </div>
      </div>
    </aside>
  )
}

function SidePreviewItem({
  icon,
  label,
  style,
  iconColor,
  chevronColor,
  open,
  active,
}: {
  icon: ReactNode
  label: string
  style: CSSProperties
  iconColor: string
  chevronColor?: string
  open?: boolean
  active?: boolean
}) {
  return (
    <div className={`flex h-9 items-center gap-2 px-2 text-sm ${active ? "font-semibold" : "font-medium"}`} style={style}>
      <span className="flex shrink-0" style={{ color: iconColor }}>
        {icon}
      </span>
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {chevronColor && (
        <span
          className="text-sm transition-transform"
          style={{
            color: chevronColor,
            transform: open ? "rotate(90deg)" : undefined,
          }}
        >
          ›
        </span>
      )}
    </div>
  )
}
