/**
 * Post-logout landing page.
 *
 * The seeder registers `<identity host>/logout` as the client's only allowed
 * post_logout_redirect_uri, and RP-initiated logout validates against exactly
 * that value — but the route did not exist, so every completed sign-out landed
 * on the 404 page. This is where the browser comes back to rest.
 */
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { AlertCircle, CheckCircle2 } from 'lucide-react'
import LoginLayout from '@/components/layout/LoginLayout'
import { Button } from '@maintainerd/maintainerd-ui'
import AuthPageHeading from '@/components/auth/AuthPageHeading'
import { useTenant } from '@/hooks/useTenant'
import { useLoginPageCopy } from '@/hooks/useLoginPageCopy'
import { useFlowLink } from '@/utils/flowContext'
import { errorCopy } from '@/services/api/errors'

export default function LogoutPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const flowTo = useFlowLink()
  const { currentTenant } = useTenant()
  const copy = useLoginPageCopy('oauth-end-session')
  // The end_session endpoint lands here with ?error=<code> when it refused the
  // logout (bad hint, unregistered redirect): the session was NOT ended, and
  // the user must be told so, not shown raw JSON (UIX-105). server_error is the
  // request itself failing, after which the session may or may not be live (UIX-252).
  const [searchParams] = useSearchParams()
  const refused = searchParams.get('error')

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <div className="space-y-6" role={refused ? 'alert' : 'status'} aria-live="polite">
        <div className="space-y-3">
          <div className="flex justify-center">
            {refused ? (
              <div className="flex size-14 items-center justify-center rounded-full bg-destructive/10">
                <AlertCircle className="size-7 text-destructive" />
              </div>
            ) : (
              <div className="flex size-14 items-center justify-center rounded-full bg-success-subtle">
                <CheckCircle2 className="size-7 text-success-text" />
              </div>
            )}
          </div>
          {refused ? (
            <AuthPageHeading
              title={t('login.logout.refusedTitle')}
              subtitle={
                refused === 'server_error'
                  ? t('login.logout.failedSubtitle')
                  : t('login.logout.refusedSubtitle', { detail: errorCopy(refused) ?? '' }).trim()
              }
            />
          ) : (
            <AuthPageHeading title={copy.title} subtitle={copy.subtitle} />
          )}
        </div>

        <div className="space-y-4">
          <Button className="w-full" onClick={() => navigate(flowTo('/login'), { replace: true })}>
            {refused ? t('common.actions.continue') : t('login.logout.signInAgain')}
          </Button>
        </div>
      </div>
    </LoginLayout>
  )
}
