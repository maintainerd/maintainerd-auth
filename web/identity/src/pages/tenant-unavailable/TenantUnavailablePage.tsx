import { Building2 } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'
import LoginLayout from '@/components/layout/LoginLayout'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import { useTenant } from '@/hooks/useTenant'

/**
 * A suspended or inactive tenant (403 tenant_unavailable, MTN-003). Not an
 * outage, so not the "our servers are down" page: nothing here gets better by
 * retrying; only the organization's administrator can change it (UIX-104).
 */
const TenantUnavailablePage = () => {
  const { t } = useTranslation()
  const { currentTenant } = useTenant()
  const name = currentTenant?.display_name || currentTenant?.name

  return (
    <LoginLayout>
      <StatusMessage
        alert
        icon={Building2}
        tone="warning"
        title={t('status.tenantUnavailable.title')}
        description={
          name ? (
            <Trans
              i18nKey="status.tenantUnavailable.descriptionNamed"
              values={{ name }}
              components={{ name: <strong className="text-foreground" /> }}
            />
          ) : (
            t('status.tenantUnavailable.description')
          )
        }
      />
    </LoginLayout>
  )
}

export default TenantUnavailablePage
