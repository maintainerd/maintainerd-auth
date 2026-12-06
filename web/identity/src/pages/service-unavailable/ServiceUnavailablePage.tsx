import { ServerCrash } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'

const ServiceUnavailablePage = () => {
  const { t } = useTranslation()
  return (
    <LoginLayout>
      <StatusMessage
        icon={ServerCrash}
        tone="danger"
        title={t('status.serviceUnavailable.title')}
        description={t('status.serviceUnavailable.description')}
      >
        <Button onClick={() => window.location.reload()}>{t('common.actions.tryAgain')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default ServiceUnavailablePage
