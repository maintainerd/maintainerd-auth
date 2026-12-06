import { useNavigate } from 'react-router-dom'
import { ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import { useAuth } from '@/hooks/useAuth'
import { useTenant } from '@/hooks/useTenant'
import { resolvePostAuthRoute } from '@/utils/postAuthRoute'

/**
 * Shown when an authenticated user opens a page they're not allowed to see
 * (e.g. a different tenant's URL). The bootstrap gate / route guard routes here.
 */
const NoAccessPage = () => {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { isAuthenticated } = useAuth()
  const { currentTenant } = useTenant()

  const handleBack = () => {
    navigate(isAuthenticated ? resolvePostAuthRoute() : '/', {
      replace: true,
    })
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <StatusMessage
        icon={ShieldAlert}
        tone="warning"
        title={t('status.noAccess.title')}
        description={t('status.noAccess.description')}
      >
        <Button onClick={handleBack}>{isAuthenticated ? t('status.noAccess.backToDashboard') : t('status.common.signIn')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default NoAccessPage
