import { AppSplash } from '@/components/ui/app-splash'
import { BrandLockup } from '@/components/brand/BrandLockup'
import type { BrandingPublic } from '@/services/api/tenants/types'
import { resolveBrandingLogoUrl } from '@/utils/branding'

type Props = {
  branding?: BrandingPublic
  /** What the wait is for — only this line changes between transition screens. */
  message?: string
}

/**
 * Full-screen bootstrap splash shown once while the app figures out where the
 * user belongs (auth + tenant initialization). Renders the same logo-and-label
 * brand mark as the login page (via BrandLockup) so the loading state matches
 * the rest of the app instead of showing a bare logo. Every transition screen
 * (bootstrap, redirecting, completing sign-in) uses this same design — only
 * the message changes.
 */
const AppLoadingScreen = ({ branding, message = 'Loading' }: Props) => {
  const companyName = branding?.company_name || 'Maintainerd'
  const logoLabel = branding?.logo_label || companyName
  const showLogoLabel = branding?.show_logo_label ?? true
  const logoDetail = branding?.logo_detail
  const logoUrl = resolveBrandingLogoUrl(branding?.logo_url)

  return (
    <AppSplash
      message={message}
      lockup={
        <BrandLockup
          logoLabel={logoLabel}
          companyName={companyName}
          showLogoLabel={showLogoLabel}
          logoUrl={logoUrl}
          logoDetail={logoDetail}
          iconSize={48}
          imgClassName="h-12 w-auto"
        />
      }
    />
  )
}

export default AppLoadingScreen
