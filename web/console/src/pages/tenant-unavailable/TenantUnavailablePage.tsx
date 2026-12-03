import { Ban } from 'lucide-react'
import { Button } from '@/components/ui/button'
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
      <div className="flex flex-col gap-8 text-center" role="alert">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-muted">
            <Ban className="size-7 text-muted-foreground" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {maintenance ? 'Down for maintenance' : 'This tenant is unavailable'}
          </h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            {maintenance
              ? 'This console is in maintenance mode. Try again later.'
              : 'Sign-in and management are turned off for this tenant. Platform administrators can change its status from the root tenant’s console.'}
          </p>
        </div>
        <Button className="w-full" variant="outline" onClick={() => window.location.reload()}>
          Try again
        </Button>
      </div>
    </LoginLayout>
  )
}

export default TenantUnavailablePage
