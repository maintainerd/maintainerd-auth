import { Navigate } from 'react-router-dom'
import { AlertTriangle } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import { useSignOut } from '@/hooks/useSignOut'
import { useTenant } from '@/hooks/useTenant'
import { LOGIN_ROUTE } from '@/utils/postAuthRoute'

/**
 * Post-logout landing (the registered post_logout_redirect_uri). A clean
 * sign-out goes straight on to /login; one whose console-session POST failed
 * says so, because the console session may still be alive (UIX-001).
 */
const LogoutPage = () => {
  const { currentTenant } = useTenant()
  const { signOut, incomplete, dismissIncomplete } = useSignOut()
  const { t } = useTranslation()

  if (!incomplete) return <Navigate to={LOGIN_ROUTE} replace />

  const dismiss = () => {
    dismissIncomplete()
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
        <Button onClick={() => void signOut()}>{t('common.actions.tryAgain')}</Button>
        <Button variant="outline" onClick={dismiss}>
          {t('status.logout.continue')}
        </Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default LogoutPage
