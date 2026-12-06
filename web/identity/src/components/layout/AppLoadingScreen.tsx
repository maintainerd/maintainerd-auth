import { useTranslation } from 'react-i18next'
import { BrandLockup } from '@/components/brand/BrandLockup'
import { useTenant } from '@/hooks/useTenant'
import { authUiTemplatePresentationFromMetadata } from '@/lib/branding/authUiTemplates'
import type { BrandingPublic } from '@/services/api/tenants/types'
import { resolveBrandingLogoUrl } from '@/utils/branding'
import { AppSplash } from '@maintainerd/maintainerd-ui'

type Props = {
  branding?: BrandingPublic | null
  /** What the wait is for — only this line changes between transition screens. */
  message?: string
}

/**
 * The single full-screen splash for every transitional state: bootstrap,
 * authorizing, signing in, signing out. Mirrors the login page brand mark
 * (tenant logo when configured, otherwise the Maintainerd icon) plus one
 * spinner and one line of text, so consecutive transition screens never
 * change design — only the message changes.
 */
const AppLoadingScreen = ({ branding, message }: Props) => {
  const { t } = useTranslation()
  const { currentTenant } = useTenant()
  const resolvedBranding = branding === undefined ? currentTenant?.branding : branding
  const companyName = resolvedBranding?.company_name || 'Maintainerd'
  const logoLabel = resolvedBranding?.identity_logo_label || resolvedBranding?.logo_label || companyName
  // Until the tenant is known the mark is the bare icon the pre-JS page paints
  // (index.html), never a default label that then flips to the tenant's brand.
  const showLogoLabel = resolvedBranding
    ? (resolvedBranding.identity_show_logo_label ?? resolvedBranding.show_logo_label ?? true)
    : false
  const logoUrl = resolveBrandingLogoUrl(resolvedBranding?.logo_url)
  const presentation = authUiTemplatePresentationFromMetadata(resolvedBranding?.metadata)

  return (
    <AppSplash
      message={t('common.status.splash', { message: message ?? t('components.appLoadingScreen.loading') })}
      lockup={
        <BrandLockup
          companyName={companyName}
          logoLabel={logoLabel}
          showLogoLabel={showLogoLabel}
          logoUrl={logoUrl}
          logoDetail={presentation.logoDetail}
          centered
        />
      }
    />
  )
}

export default AppLoadingScreen
