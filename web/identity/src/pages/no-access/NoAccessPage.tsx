import { useNavigate } from 'react-router-dom'
import { ShieldAlert } from 'lucide-react'
import { Button } from '@/components/ui/button'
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
        title="You don't have access"
        description="You're not allowed to view this page. If you think this is a mistake, contact your administrator."
      >
        <Button onClick={handleBack}>{isAuthenticated ? 'Back to the app' : 'Back to sign in'}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default NoAccessPage
