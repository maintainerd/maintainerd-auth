import { Navigate } from 'react-router-dom'
import { AlertTriangle } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import { useTenant } from '@/hooks/useTenant'
import { logout, LOGOUT_INCOMPLETE_KEY } from '@/services/api/auth'
import { LOGIN_ROUTE } from '@/utils/postAuthRoute'

function logoutIncomplete(): boolean {
  try {
    return window.sessionStorage.getItem(LOGOUT_INCOMPLETE_KEY) === '1'
  } catch {
    return false
  }
}

/**
 * Post-logout landing (the registered post_logout_redirect_uri). A clean
 * sign-out goes straight on to /login; one whose console-session POST failed
 * says so, because the console session may still be alive (UIX-001).
 */
const LogoutPage = () => {
  const { currentTenant, identityUrl } = useTenant()
  const { t } = useTranslation()

  if (!logoutIncomplete()) return <Navigate to={LOGIN_ROUTE} replace />

  const dismiss = () => {
    window.sessionStorage.removeItem(LOGOUT_INCOMPLETE_KEY)
    window.location.replace(LOGIN_ROUTE)
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <StatusMessage
        alert
        icon={AlertTriangle}
        tone="warning"
        title={t('status.logout.title')}
        description={t('status.logout.description')}
      >
        <Button onClick={() => void logout(identityUrl)}>{t('common.actions.tryAgain')}</Button>
        <Button variant="outline" onClick={dismiss}>
          {t('status.logout.continue')}
        </Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default LogoutPage
