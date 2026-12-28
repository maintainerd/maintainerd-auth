import { useState } from 'react'
import { LogIn } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import LoginLayout from '@/components/layout/LoginLayout'
import { useConsoleSignIn } from '@/hooks/useConsoleSignIn'
import { useTenant } from '@/hooks/useTenant'
import { useToast } from '@/hooks/useToast'

/**
 * Public login page for the console.
 *
 * This is an unprotected route: it never auto-redirects. It simply offers a
 * Sign in button that starts the hosted-identity OAuth2 flow. Logging out lands
 * the user here, so logout actually sticks instead of immediately bouncing back
 * through SSO. Automatic OAuth redirects only happen on protected routes.
 *
 * The target tenant is identified by the host subdomain and resolved into
 * `currentTenant` by the boot sequence, which never renders this page without
 * one.
 */
const LoginPage = () => {
  const { currentTenant } = useTenant()
  const signIn = useConsoleSignIn()
  const { showError } = useToast()
  const { t } = useTranslation()
  const [redirecting, setRedirecting] = useState(false)

  const companyName = currentTenant?.branding?.company_name || 'Maintainerd'

  const handleLogin = async () => {
    if (!signIn.canStart) return
    setRedirecting(true)
    try {
      await signIn.start()
    } catch (error) {
      console.error('[console-oauth] sign-in failed to start', error)
      showError(t('status.login.startFailed'))
      setRedirecting(false)
    }
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <div className="flex flex-col gap-8 text-center">
        <div className="flex flex-col items-center gap-3">
          <h1 className="[overflow-wrap:anywhere] text-2xl font-semibold tracking-tight">{t('status.login.title', { companyName })}</h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            {t('status.login.subtitle')}
          </p>
        </div>
        <Button
          className="w-full"
          onClick={handleLogin}
          disabled={redirecting || !signIn.canStart}
        >
          <LogIn className="mr-2 size-4" />
          {redirecting ? t('status.common.redirecting') : t('status.common.signIn')}
        </Button>
      </div>
    </LoginLayout>
  )
}

export default LoginPage
