import { SearchX, ServerCrash } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button, StatusMessage } from '@maintainerd/maintainerd-ui'
import LoginLayout from '@/components/layout/LoginLayout'
import { useTenant } from '@/hooks/useTenant'

/**
 * Why there is no console to show: the backend cannot be reached, the
 * deployment names no identity origin to sign in at (so a guessed host is never
 * used), or the backend knows no tenant with this address.
 */
const REASONS = {
  unreachable: { icon: ServerCrash, tone: 'danger', titleKey: 'status.serviceUnavailable.title', descriptionKey: 'status.serviceUnavailable.description' },
  misconfigured: { icon: ServerCrash, tone: 'danger', titleKey: 'status.serviceUnavailable.misconfiguredTitle', descriptionKey: 'status.serviceUnavailable.misconfiguredDescription' },
  unknownAddress: { icon: SearchX, tone: 'info', titleKey: 'status.unknownAddress.title', descriptionKey: 'status.unknownAddress.description' },
} as const

const ServiceUnavailablePage = ({ reason = 'unreachable' }: { reason?: keyof typeof REASONS }) => {
  const { currentTenant } = useTenant()
  const { t } = useTranslation()
  const { icon, tone, titleKey, descriptionKey } = REASONS[reason]

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <StatusMessage icon={icon} tone={tone} title={t(titleKey)} description={t(descriptionKey)}>
        <Button onClick={() => window.location.reload()}>{t('common.actions.tryAgain')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default ServiceUnavailablePage
