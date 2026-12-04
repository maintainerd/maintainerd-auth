import { Building2 } from 'lucide-react'
import LoginLayout from '@/components/layout/LoginLayout'
import { StatusMessage } from '@/components/feedback/StatusMessage'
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
    <LoginLayout>
      <StatusMessage
        alert
        icon={Building2}
        tone="warning"
        title="Sign-in is unavailable"
        description={
          <>
            Sign-in for {name ? <strong className="text-foreground">{name}</strong> : 'this organization'} is
            not available right now. Contact your administrator.
          </>
        }
      />
    </LoginLayout>
  )
}

export default TenantUnavailablePage
