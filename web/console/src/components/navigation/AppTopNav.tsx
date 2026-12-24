import { useTranslation } from "react-i18next"
import type { ParseKeys } from "i18next"
import {
  Avatar,
  AvatarFallback,
  AvatarImage,
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Badge,
  cn,
  useSidebar,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { FeatureSearch } from "@/components/navigation/FeatureSearch"
import { CreateMenu } from "@/components/navigation/CreateMenu"
import { useAuth } from "@/hooks/useAuth"
import { useTenant } from "@/hooks/useTenant"
import { useSignOut } from "@/hooks/useSignOut"
import { resolveBrandingLogoUrl } from "@/utils/branding"
import { openIdentityAccount } from "@/lib/identityAccountUrl"
import {
  BookOpen,
  ChevronDown,
  Code2,
  ExternalLink,
  HelpCircle,
  LogOut,
  MenuIcon,
  Shield,
  MessageSquare,
  User,
} from "lucide-react"

const resourceLinks: { titleKey: ParseKeys; icon: typeof BookOpen; href: string }[] = [
  { titleKey: "components.topNav.resources.documentation", icon: BookOpen, href: "#" },
  { titleKey: "components.topNav.resources.apiReference", icon: Code2, href: "#" },
  { titleKey: "components.topNav.resources.community", icon: MessageSquare, href: "#" },
]

// shortcut: the package's SidebarTrigger hard-codes an English "Toggle Sidebar"
// label; this is its markup with the translated one. Use the package's once a
// release takes the label as a prop (UIX-210).
function SidebarTrigger({ className, onClick, ...props }: React.ComponentProps<typeof Button>) {
  const { t } = useTranslation()
  const { toggleSidebar } = useSidebar()

  return (
    <Button
      data-sidebar="trigger"
      data-slot="sidebar-trigger"
      variant="ghost"
      size="icon"
      className={cn("size-7", className)}
      onClick={(event) => {
        onClick?.(event)
        toggleSidebar()
      }}
      {...props}
    >
      <MenuIcon />
      <span className="sr-only">{t("components.sidebarPrimitive.toggle")}</span>
    </Button>
  )
}

export function AppTopNav() {
  const { t } = useTranslation()
  const { profile } = useAuth()
  const { currentTenant, identityUrl: tenantIdentityUrl } = useTenant()
  const { signOut } = useSignOut()
  const branding = currentTenant?.branding

  const displayName = profile?.display_name || profile?.email || t("components.topNav.defaultUser")
  const initials = displayName.slice(0, 2).toUpperCase()
  const logoLabel = branding?.logo_label || branding?.company_name || "Maintainerd-Auth"
  const logoDetail = branding?.logo_detail
  const showLogoLabel = branding?.show_logo_label ?? true
  const logoSrc = resolveBrandingLogoUrl(branding?.logo_url) ?? "/logo.png"

  return (
    <header
      data-console-top-panel
      className="fixed inset-x-0 top-0 z-30 flex h-14 items-center border-b border-[#1e293b] bg-[#0f172a] px-4 text-white sm:px-6"
    >
      <div className="flex min-w-0 flex-1 items-center gap-3">
        <SidebarTrigger
          data-console-top-control
          className="size-10 bg-white/5 text-[var(--md-top-control-text,#cbd5e1)] hover:bg-white/10 hover:text-white active:!bg-white/15 active:!text-white"
        />
        <img src={logoSrc} alt={logoLabel} className="h-7 w-auto shrink-0" />
        {showLogoLabel && (
          <span className="min-w-0 hidden md:inline">
            <div
              data-console-top-logo-label
              className={`font-semibold leading-none text-white ${logoDetail ? "text-sm" : "text-lg"}`}
            >
              {logoLabel}
            </div>
            {logoDetail && (
              <div className="mt-1 truncate text-[11px] leading-none text-[var(--md-top-control-text,#cbd5e1)]/70">
                {logoDetail}
              </div>
            )}
          </span>
        )}
        <div className="hidden items-center gap-2 sm:flex ml-6">
          {/* The current tenant, as context only: each console is one tenant's
              console; other tenants are reached through Tenants → details (UIX-099). */}
          {currentTenant && (
            <span
              data-console-tenant-label
              title={t("components.topNav.currentTenant")}
              className="flex h-10 min-w-0 max-w-56 items-center gap-2 rounded-md border border-[var(--md-top-dropdown-border,#334155)] bg-white/5 px-2 text-sm text-[var(--md-top-control-text,#cbd5e1)]"
            >
              <span className="truncate font-medium">{currentTenant.display_name || currentTenant.name}</span>
              {currentTenant.is_system && (
                <Badge variant="secondary" className="h-4 shrink-0 gap-0.5 px-1 text-[10px]">
                  <Shield className="size-2.5" />
                  {t("components.topNav.root")}
                </Badge>
              )}
            </span>
          )}
          <FeatureSearch className="w-80" />
        </div>
      </div>

      <div className="ml-3 flex shrink-0 items-center gap-1.5">
        <CreateMenu />

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              data-console-top-control
              variant="ghost"
              size="icon"
              aria-label={t("components.topNav.helpResources")}
              className="bg-white/5 text-[var(--md-top-control-text,#cbd5e1)] hover:bg-white/10 hover:text-white active:!bg-white/15 active:!text-white data-[state=open]:!bg-white/15 data-[state=open]:!text-white"
            >
              <HelpCircle className="size-5" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent className="w-48" align="end">
            <DropdownMenuLabel className="font-normal text-muted-foreground">
              {t("components.topNav.resourcesHeading")}
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            {resourceLinks.map((link) => (
              <DropdownMenuItem key={link.titleKey} asChild className="cursor-pointer">
                <a href={link.href} target="_blank" rel="noopener noreferrer">
                  <link.icon className="mr-2 h-4 w-4" />
                  {t(link.titleKey)}
                </a>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              data-console-top-profile-trigger
              variant="ghost"
              className="flex items-center gap-2 bg-white/5 px-2 text-white hover:bg-white/10 hover:text-white active:!bg-white/15 active:!text-white data-[state=open]:!bg-white/15 data-[state=open]:!text-white"
            >
              <Avatar className="h-8 w-8 shrink-0">
                <AvatarImage src={undefined} alt={displayName} />
                <AvatarFallback className="bg-white/10 text-xs text-white">
                  {initials}
                </AvatarFallback>
              </Avatar>
              <span className="hidden max-w-40 truncate text-sm font-medium lg:inline">{displayName}</span>
              <ChevronDown className="hidden h-4 w-4 text-[var(--md-top-control-text,#cbd5e1)]/70 sm:block" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent className="w-56" align="end">
            <DropdownMenuLabel className="font-normal">
              <div className="flex flex-col space-y-1">
                <p className="text-sm font-medium leading-none">{displayName}</p>
                <p className="text-xs leading-none text-muted-foreground">
                  {profile?.email || ""}
                </p>
              </div>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            {/* Self-service lives in the identity app, not here. One
                implementation instead of two that drift. */}
            <DropdownMenuItem
              className="cursor-pointer"
              onClick={() => openIdentityAccount(tenantIdentityUrl)}
            >
              <User className="mr-2 h-4 w-4" />
              {t("components.topNav.myAccount")}
              <ExternalLink className="ml-auto h-3.5 w-3.5 text-muted-foreground" />
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem className="cursor-pointer" onClick={() => void signOut()}>
              <LogOut className="mr-2 h-4 w-4" />
              {t("components.topNav.logOut")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </header>
  )
}
