import { useNavigate } from 'react-router-dom'
import { ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import { useAuth } from '@/hooks/useAuth'
import { useTenant } from '@/hooks/useTenant'
import { resolvePostAuthRoute, LOGIN_ROUTE } from '@/utils/postAuthRoute'

/**
 * Shown when an authenticated user opens a page they're not allowed to see
 * (e.g. a different tenant's URL). The bootstrap gate / route guard routes here.
 */
const NoAccessPage = () => {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { isAuthenticated, account } = useAuth()
  const { currentTenant } = useTenant()

  const handleBack = () => {
    navigate(isAuthenticated ? resolvePostAuthRoute(account, currentTenant) : LOGIN_ROUTE, {
      replace: true,
    })
  }

  return (
    <LoginLayout>
      <StatusMessage
        icon={ShieldAlert}
        tone="warning"
        title={t(isAuthenticated ? 'loginPages.no-access-authenticated.title' : 'loginPages.no-access-guest.title')}
        description={t(isAuthenticated ? 'loginPages.no-access-authenticated.subtitle' : 'loginPages.no-access-guest.subtitle')}
      >
        <Button onClick={handleBack}>{isAuthenticated ? t('status.noAccess.backToApp') : t('common.actions.backToSignIn')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default NoAccessPage
