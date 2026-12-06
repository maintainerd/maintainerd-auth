import { ServerCrash } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import { useTenant } from '@/hooks/useTenant'

/**
 * The console cannot reach its backend, or (`misconfigured`) the deployment
 * names no identity origin to sign in at, so a guessed host is never used.
 */
const ServiceUnavailablePage = ({ misconfigured = false }: { misconfigured?: boolean }) => {
  const { currentTenant } = useTenant()
  const { t } = useTranslation()

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <StatusMessage
        icon={ServerCrash}
        tone="danger"
        title={misconfigured ? t('status.serviceUnavailable.misconfiguredTitle') : t('status.serviceUnavailable.title')}
        description={
          misconfigured
            ? t('status.serviceUnavailable.misconfiguredDescription')
            : t('status.serviceUnavailable.description')
        }
      >
        <Button onClick={() => window.location.reload()}>{t('common.actions.tryAgain')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default ServiceUnavailablePage
