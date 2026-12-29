import { brandLabel } from "@maintainerd/auth-platform/lib/brandNames"
import { useTranslation } from "react-i18next"
import type { ParseKeys } from "i18next"
import {
  Avatar,
  AvatarFallback,
  AvatarImage,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  TopBar,
  TopBarButton,
  cn,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { FeatureSearch } from "@/components/navigation/FeatureSearch"
import { CreateMenu } from "@/components/navigation/CreateMenu"
import { useAuth } from "@/hooks/useAuth"
import { useTenant } from "@/hooks/useTenant"
import { useSignOut } from "@/hooks/useSignOut"
import { brandImage, resolveBrandingLogoUrl } from "@/utils/branding"
import { openIdentityAccount } from "@/lib/identityAccountUrl"
import {
  BookOpen,
  ChevronDown,
  Code2,
  ExternalLink,
  HelpCircle,
  LogOut,
  MessageSquare,
  User,
} from "lucide-react"

const REPO = "https://github.com/maintainerd/maintainerd-auth"

const resourceLinks: { titleKey: ParseKeys; icon: typeof BookOpen; href: string }[] = [
  { titleKey: "components.topNav.resources.documentation", icon: BookOpen, href: `${REPO}/blob/main/docs/overview.md` },
  { titleKey: "components.topNav.resources.apiReference", icon: Code2, href: `${REPO}/blob/main/docs/openapi.yaml` },
  { titleKey: "components.topNav.resources.community", icon: MessageSquare, href: `${REPO}/issues` },
]

export function AppTopNav() {
  const { t } = useTranslation()
  const { profile } = useAuth()
  const { currentTenant, identityUrl: tenantIdentityUrl } = useTenant()
  const { signOut } = useSignOut()
  const branding = currentTenant?.branding

  const displayName = profile?.display_name || profile?.email || t("components.topNav.defaultUser")
  const initials = displayName.slice(0, 2).toUpperCase()
  const logoLabel = brandLabel(branding?.logo_label, branding?.company_name, "Maintainerd-Auth")
  const logoDetail = branding?.logo_detail
  const showLogoLabel = branding?.show_logo_label ?? true
  const logoSrc = resolveBrandingLogoUrl(brandImage(branding, "logo_dark_url") || branding?.logo_url) ?? "/logo.png"

  return (
    <TopBar
      menuLabel={t("components.sidebarPrimitive.toggle")}
      brand={
        <>
          <img src={logoSrc} alt={logoLabel} className="h-7 w-auto shrink-0 max-[359px]:hidden" />
          {showLogoLabel && (
            <span data-md-top-logo-label className="hidden min-w-0 whitespace-nowrap lg:block">
              <span className={cn("block font-semibold leading-none", logoDetail ? "text-sm" : "text-lg")}>{logoLabel}</span>
              {logoDetail && <span className="mt-1 block truncate text-[11px] leading-none opacity-80">{logoDetail}</span>}
            </span>
          )}
        </>
      }
      // An icon on a phone.
      search={<FeatureSearch className="w-10 md:w-72 lg:w-80" />}
      actions={
        <>
        <CreateMenu />

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <TopBarButton
              aria-label={t("components.topNav.helpResources")}
            >
              <HelpCircle className="size-5" />
            </TopBarButton>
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
            <TopBarButton variant="profile">
              <Avatar className="h-8 w-8 shrink-0">
                <AvatarImage src={undefined} alt={displayName} />
                <AvatarFallback className="bg-current/10 text-xs text-inherit">
                  {initials}
                </AvatarFallback>
              </Avatar>
              <span className="hidden max-w-40 truncate text-sm font-medium lg:inline">{displayName}</span>
              <ChevronDown className="hidden h-4 w-4 opacity-70 sm:block" />
            </TopBarButton>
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
        </>
      }
    />
  )
}
