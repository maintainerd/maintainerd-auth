import { Navigate } from 'react-router-dom'
import { AlertTriangle } from 'lucide-react'
import { Button } from '@/components/ui/button'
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

  if (!logoutIncomplete()) return <Navigate to={LOGIN_ROUTE} replace />

  const dismiss = () => {
    window.sessionStorage.removeItem(LOGOUT_INCOMPLETE_KEY)
    window.location.replace(LOGIN_ROUTE)
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <div className="flex flex-col gap-8 text-center" role="alert">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-warning-subtle">
            <AlertTriangle className="size-7 text-warning-text" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">Sign-out did not complete</h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            Your single sign-on session has ended, but the console could not end its own session.
            Try again, or close the browser before leaving this device.
          </p>
        </div>
        <div className="flex flex-col gap-2">
          <Button className="w-full" onClick={() => void logout(identityUrl)}>
            Try again
          </Button>
          <Button className="w-full" variant="outline" onClick={dismiss}>
            Continue to sign in
          </Button>
        </div>
      </div>
    </LoginLayout>
  )
}

export default LogoutPage
