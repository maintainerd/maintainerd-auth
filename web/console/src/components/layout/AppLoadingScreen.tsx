import { useTranslation } from 'react-i18next'
import { BrandLockup } from '@/components/brand/BrandLockup'
import { useTenant } from '@/hooks/useTenant'
import { resolveBrandingLogoUrl } from '@/utils/branding'
import { AppSplash } from '@maintainerd/maintainerd-ui'

/**
 * The one full-screen splash: boot, and the sign-in hand-overs ("Redirecting
 * to sign-in", "Completing sign-in"). Only the message changes between them.
 *
 * Branding comes from the store, the one source. Until the tenant is known the
 * mark is the bare icon the pre-JS page paints (index.html), never a default
 * label that then flips to the tenant's brand (UIX-013).
 */
const AppLoadingScreen = ({ message }: { message?: string }) => {
  const { t } = useTranslation()
  const branding = useTenant().currentTenant?.branding
  const companyName = branding?.company_name || 'Maintainerd'

  return (
    <AppSplash
      message={t('common.status.splash', { message: message ?? t('components.loadingScreen.loading') })}
      lockup={
        <BrandLockup
          logoLabel={branding?.logo_label || companyName}
          companyName={companyName}
          showLogoLabel={branding ? (branding.show_logo_label ?? true) : false}
          logoUrl={resolveBrandingLogoUrl(branding?.logo_url)}
          logoDetail={branding?.logo_detail}
          iconSize={48}
          imgClassName="h-12 w-auto"
        />
      }
    />
  )
}

export default AppLoadingScreen
