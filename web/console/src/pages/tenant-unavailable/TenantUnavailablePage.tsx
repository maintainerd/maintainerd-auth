import { Ban } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import { useTenant } from '@/hooks/useTenant'

/**
 * Shown when the backend answers `tenant_unavailable` (suspended or inactive)
 * or `maintenance_mode`. It never starts sign-in: the tenant admits none, so
 * an SSO redirect would only bounce through identity (UIX-005). The backend
 * does not say publicly which state the tenant is in (TEN-025), so the copy
 * stays generic.
 */
const TenantUnavailablePage = ({ code }: { code?: string | null }) => {
  const { currentTenant } = useTenant()
  const { t } = useTranslation()
  const maintenance = code === 'maintenance_mode'

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <StatusMessage
        alert
        icon={Ban}
        title={maintenance ? t('status.tenantUnavailable.maintenanceTitle') : t('status.tenantUnavailable.title')}
        description={
          maintenance
            ? t('status.tenantUnavailable.maintenanceDescription')
            : t('status.tenantUnavailable.description')
        }
      >
        <Button variant="outline" onClick={() => window.location.reload()}>
          {t('common.actions.tryAgain')}
        </Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default TenantUnavailablePage
