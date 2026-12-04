import { Ban } from 'lucide-react'
import { Button } from '@/components/ui/button'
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
  const maintenance = code === 'maintenance_mode'

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <StatusMessage
        alert
        icon={Ban}
        title={maintenance ? 'Down for maintenance' : 'This tenant is unavailable'}
        description={
          maintenance
            ? 'This console is in maintenance mode. Try again later.'
            : 'Sign-in and management are turned off for this tenant. Platform administrators can change its status from the root tenant’s console.'
        }
      >
        <Button variant="outline" onClick={() => window.location.reload()}>
          Try again
        </Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default TenantUnavailablePage
