import { brandDetail, brandLabel } from '@maintainerd/auth-platform/lib/brandNames'
import { CONTENT_ID, SkipLink } from '@maintainerd/auth-platform/components/SkipLink'
import { useEffect, useRef } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { cn, Button } from '@maintainerd/maintainerd-ui'
import {
  User, Shield, Smartphone, Monitor, Settings, Database,
  LogOut, Link2, AppWindow,
} from 'lucide-react'
import { useMutation } from '@tanstack/react-query'
import { useAuth } from '@/hooks/useAuth'
import { useTenant } from '@/hooks/useTenant'
import { useRestoreFocusAfterDialog } from '@maintainerd/auth-platform/hooks/useRestoreFocusAfterDialog'
import { BrandLockup } from '@/components/brand/BrandLockup'
import { authUiTemplatePresentationFromMetadata } from '@/lib/branding/authUiTemplates'
import { darkSurfaceLogoUrl } from '@/utils/branding'

const navItems = [
  { href: '/account/profile', labelKey: 'components.accountLayout.nav.profile', icon: User },
  { href: '/account/security', labelKey: 'components.accountLayout.nav.security', icon: Shield },
  { href: '/account/sessions', labelKey: 'components.accountLayout.nav.sessions', icon: Monitor },
  { href: '/account/devices', labelKey: 'components.accountLayout.nav.devices', icon: Smartphone },
  { href: '/account/mfa', labelKey: 'components.accountLayout.nav.mfa', icon: Shield },
  { href: '/account/identities', labelKey: 'components.accountLayout.nav.identities', icon: Link2 },
  { href: '/oauth/grants', labelKey: 'components.accountLayout.nav.grants', icon: AppWindow },
  { href: '/account/settings', labelKey: 'components.accountLayout.nav.settings', icon: Settings },
  { href: '/account/data', labelKey: 'components.accountLayout.nav.data', icon: Database },
] as const

// Pages opened from another one: their menu entry is that page's.
const PARENT_PAGE: Record<string, string> = { '/account/phone': '/account/security', '/account/delete': '/account/data' }

const accountMenuClass =
  'flex h-9 items-center gap-2.5 rounded-md border border-transparent px-2 text-sm font-medium transition-colors [&>svg]:size-[18px]'

const accountMenuActiveClass =
  'auth-account-nav-active font-semibold shadow-sm'

export default function AccountLayout({
  children,
  title,
}: {
  children: React.ReactNode
  title?: string
}) {
  const { t } = useTranslation()
  const location = useLocation()
  const activeItem = useRef<HTMLAnchorElement>(null)

  // On a phone the menu is a strip of nine: keep the open page's entry in sight.
  useEffect(() => {
    activeItem.current?.scrollIntoView?.({ block: 'nearest', inline: 'center' })
  }, [location.pathname])

  const navigate = useNavigate()
  const { currentTenant } = useTenant()

  // A dialog opened from state hands focus back to its opener on close (UIX-307).
  useRestoreFocusAfterDialog()

  const { logout } = useAuth()

  // Sign out through the auth store, not the bare API call.
  //
  // This used to call the logout endpoint directly and redirect from onSuccess,
  // which left two holes. The store never saw the logout, so Redux still held
  // isAuthenticated: true and a stale account — the shell kept rendering as a
  // signed-in user. And because onSuccess only fires on a 2xx, any error
  // response (most commonly a 401 when the session was already revoked from the
  // other surface in this browser) skipped the redirect entirely and left the
  // user sitting on an account page that no longer had a session behind it.
  //
  // The store's logout clears auth state on BOTH fulfilled and rejected, so the
  // navigation belongs in onSettled: whatever the server said, this browser is
  // signed out locally and must land on /login.
  const logoutMutation = useMutation({
    mutationFn: logout,
    onSettled: () => navigate('/login', { replace: true }),
  })

  const companyName = currentTenant?.branding?.company_name || 'Maintainerd'
  const logoLabel = brandLabel(
    currentTenant?.branding?.identity_logo_label || currentTenant?.branding?.logo_label,
    companyName,
  )
  const showLogoLabel =
    currentTenant?.branding?.identity_show_logo_label ??
    currentTenant?.branding?.show_logo_label ??
    true
  const presentation = authUiTemplatePresentationFromMetadata(currentTenant?.branding?.metadata)

  return (
    <div data-auth-identity-account-shell className="auth-account-shell min-h-screen">
      <SkipLink>{t('common.a11y.skipToContent')}</SkipLink>
      {/* Top navigation */}
      <header data-md-top-panel className="auth-account-header fixed inset-x-0 top-0 z-50 h-14 border-b">
        <div className="mx-auto flex h-14 max-w-5xl items-center px-4">
          <Link to="/account/profile" className="flex items-center gap-2">
            <BrandLockup
              companyName={companyName}
              logoLabel={logoLabel}
              showLogoLabel={showLogoLabel}
              logoUrl={darkSurfaceLogoUrl(currentTenant?.branding)}
              logoClassName="size-7"
              logoDetail={brandDetail(presentation.logoDetail, companyName)}
              topPanelLabel
            />
          </Link>

          <div className="ml-auto flex items-center gap-3">
            <Button
              variant="ghost"
              size="sm"
              data-md-top-logout
              className="gap-2"
              onClick={() => logoutMutation.mutate()}
              disabled={logoutMutation.isPending}
            >
              <LogOut className="size-4" />
              <span className="sr-only sm:not-sr-only">{t('common.actions.signOut')}</span>
            </Button>
          </div>
        </div>
      </header>

      <div className="mx-auto max-w-5xl px-4 pb-8 pt-20">
        {/* Stacks on mobile. The sidebar is a fixed 224px and cannot shrink, so
            side-by-side at 375px left the main column around 95px wide and every
            account page unusable. Below md the nav becomes a horizontally
            scrollable strip above the content instead. */}
        <div className="flex flex-col gap-6 md:flex-row">
          {/* Sidebar */}
          <nav
            aria-label={t('components.accountLayout.section')}
            data-md-sidebar
            className="-mx-4 w-auto self-stretch px-4 md:mx-0 md:w-56 md:shrink-0 md:space-y-1 md:self-start md:px-0"
          >
            <p
              data-md-sidebar-section
              data-md-sidebar-section-label
              className="mb-3 hidden items-center px-2 text-xs font-semibold text-muted-foreground md:flex"
            >
              {t('components.accountLayout.section')}
            </p>
            {/* Horizontal, edge-to-edge and scrollable on mobile; a plain
                vertical list from md up. */}
            <div className="flex gap-1 overflow-x-auto pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden md:flex-col md:gap-0 md:space-y-1 md:overflow-visible md:pb-0">
            {navItems.map(({ href, labelKey, icon: Icon }) => {
              const page = PARENT_PAGE[location.pathname] ?? location.pathname
              const active = page === href || page.startsWith(href + '/')
              return (
                <Link
                  key={href}
                  ref={active ? activeItem : undefined}
                  aria-current={active ? 'page' : undefined}
                  to={href}
                  data-md-sidebar-item
                  data-active={active ? 'true' : undefined}
                  className={cn(
                    accountMenuClass,
                    // Must not wrap or shrink inside the scroll strip, and needs
                    // a 40px touch target on a phone.
                    'h-10 shrink-0 whitespace-nowrap px-3 md:h-9 md:px-2',
                    active
                      ? accountMenuActiveClass
                      : 'text-muted-foreground hover:bg-muted hover:text-foreground',
                  )}
                >
                  <Icon className="size-4 shrink-0" />
                  {t(labelKey)}
                </Link>
              )
            })}
            </div>
          </nav>

          {/* Main content */}
          <main id={CONTENT_ID} tabIndex={-1} className="min-w-0 flex-1">
            {title && <h1 className="mb-6 text-2xl font-bold">{title}</h1>}
            {children}
          </main>
        </div>
      </div>
    </div>
  )
}
