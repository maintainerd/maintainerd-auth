import { Building2 } from 'lucide-react'
import LoginLayout from '@/components/layout/LoginLayout'
import { useTenant } from '@/hooks/useTenant'

/**
 * A suspended or inactive tenant (403 tenant_unavailable, MTN-003). Not an
 * outage, so not the "our servers are down" page: nothing here gets better by
 * retrying; only the organization's administrator can change it (UIX-104).
 */
const TenantUnavailablePage = () => {
  const { currentTenant } = useTenant()
  const name = currentTenant?.display_name || currentTenant?.name

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <div className="flex flex-col gap-8 text-center" role="alert">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-warning-subtle">
            <Building2 className="size-7 text-warning-text" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">Sign-in is unavailable</h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            Sign-in for {name ? <strong className="text-foreground">{name}</strong> : 'this organization'} is
            not available right now. Contact your administrator.
          </p>
        </div>
      </div>
    </LoginLayout>
  )
}

export default TenantUnavailablePage
