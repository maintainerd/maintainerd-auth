import { useNavigate } from 'react-router-dom'
import { Compass } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'

/**
 * Catch-all page for unknown routes. Keeps the user inside the branded shell
 * and offers a clear path back to sign in instead of a blank screen.
 */
const NotFoundPage = () => {
  const navigate = useNavigate()
  const { t } = useTranslation()

  return (
    <LoginLayout>
      <StatusMessage
        icon={Compass}
        title={t('loginPages.not-found.title')}
        description={t('loginPages.not-found.subtitle')}
      >
        <Button onClick={() => navigate('/login', { replace: true })}>{t('common.actions.backToSignIn')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default NotFoundPage
