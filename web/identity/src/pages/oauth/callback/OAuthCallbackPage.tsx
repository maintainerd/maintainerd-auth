/**
 * Landing page for the first-party federated login round trip.
 *
 * The backend's broker callback redirects here with `?code=…&state=…` after the
 * upstream identity provider authenticates the user. This page validates the
 * state it stashed before the redirect, exchanges the code for an httpOnly
 * cookie session, then hands off to the shared post-auth routing rule so a
 * federated sign-in lands exactly where a password sign-in would.
 *
 * Only reachable for flows this app started (see utils/oauthFlow); a third-party
 * authorize request redirects to its own client's redirect_uri, not here.
 */
import { useEffect, useRef, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { AlertCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import LoginLayout from '@/components/layout/LoginLayout'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { Button } from '@maintainerd/maintainerd-ui'
import { useAuth } from '@/hooks/useAuth'
import { useTenant } from '@/hooks/useTenant'
import { useExchangeAuthorizationCode } from '@/hooks/useOAuth'
import { finishAuthStep } from '@/utils/oauthContinuation'
import { clearPendingOAuthFlow, consumePendingOAuthFlow, type PendingOAuthFlow } from '@/utils/oauthFlow'
import { reauthenticateRoute, safeAccountReturnTo, safeAuthorizeContinuation } from '@/utils/oauthRedirect'
import AuthPageHeading from '@/components/auth/AuthPageHeading'
import { useLoginPageCopy } from '@/hooks/useLoginPageCopy'
import { useFlowLink } from '@/utils/flowContext'
import { errorCopy as copyFor } from '@/services/api/errors'

/** Where "Back to sign in" resumes: the flow's own continuation, only when it
 *  passes the same guards the success path uses (TST-022 case 4). */
function retryRoute(flow: PendingOAuthFlow | null): string | null {
  if (!flow) return null
  const returnTo = safeAuthorizeContinuation(flow.continueTo) ?? safeAccountReturnTo(flow.returnTo)
  return returnTo ? reauthenticateRoute(returnTo) : null
}

export default function OAuthCallbackPage() {
  const [searchParams] = useSearchParams()
  const { t } = useTranslation()
  const flowTo = useFlowLink()
  const navigate = useNavigate()
  const { refreshAccount } = useAuth()
  const { currentTenant } = useTenant()
  const { mutateAsync: exchangeAuthorizationCode } = useExchangeAuthorizationCode()
  const [error, setError] = useState<string | null>(null)
  const [backTo, setBackTo] = useState<string | null>(null)
  const loadingCopy = useLoginPageCopy('oauth-authorize-loading')
  const errorCopy = useLoginPageCopy('oauth-authorize-error')
  // The exchange is single-use: React 18 StrictMode double-invokes effects in
  // development, and replaying the code would revoke the session it just issued.
  const startedRef = useRef(false)

  useEffect(() => {
    if (startedRef.current) return
    startedRef.current = true

    async function run() {
      const code = searchParams.get('code')
      const state = searchParams.get('state')

      // The provider can also report failure on the redirect rather than in the
      // exchange. Its code maps to our own copy; the free-text
      // error_description from the URL is not rendered in the branded card
      // (content spoofing, UIX-108).
      const providerError = searchParams.get('error')
      if (providerError) {
        // Spends the flow either way; its continuation survives only when the
        // provider echoed our own state back.
        setBackTo(retryRoute(consumePendingOAuthFlow(state ?? '')))
        setError(copyFor(providerError) ?? i18n.t('oauth.callback.providerDeclined'))
        return
      }

      if (!code || !state) {
        clearPendingOAuthFlow()
        setError(i18n.t('oauth.callback.incomplete'))
        return
      }

      // Consuming on a state match is the app's only CSRF defence on this leg:
      // a code injected by a third party has no matching stashed state.
      const flow = consumePendingOAuthFlow(state)
      if (!flow) {
        setError(i18n.t('oauth.callback.expired'))
        return
      }
      setBackTo(retryRoute(flow))

      await exchangeAuthorizationCode({
        clientId: flow.clientId,
        code,
        redirectUri: flow.redirectUri,
        codeVerifier: flow.codeVerifier,
      })

      // The session now lives in httpOnly cookies; re-sync so routing sees the
      // real email_verified / profile state.
      const account = await refreshAccount()

      // Downstream-app broker login: a console (or other) authorize request sent
      // the user here to log into the identity app via an external provider. The
      // IdP session now exists on this host, so resume that ORIGINAL authorize —
      // it will issue the downstream code from the session (no second external
      // round-trip). Only a same-origin OAuth-interaction path is honored, so a
      // tampered value can never redirect off-origin.
      const continueTo = safeAuthorizeContinuation(flow.continueTo)
      if (continueTo) {
        navigate(continueTo, { replace: true })
        return
      }

      // Direct identity-app login: apply the shared post-auth routing rule.
      finishAuthStep({ account, tenant: currentTenant, returnTo: flow.returnTo, navigate })
    }

    run().catch((err: unknown) => {
      setError(err instanceof Error ? err.message : i18n.t('oauth.callback.failed'))
    })
  }, [currentTenant, navigate, refreshAccount, searchParams, exchangeAuthorizationCode])

  if (error) {
    return (
      <LoginLayout branding={currentTenant?.branding}>
        <div className="space-y-6" role="alert" aria-live="polite">
          <div className="space-y-3">
            <div className="flex justify-center">
              <div className="flex size-14 items-center justify-center rounded-full bg-destructive/10">
                <AlertCircle className="size-7 text-destructive" />
              </div>
            </div>
            {/* Shares the authorize round-trip's branded copy — this page is the
                tail of that same flow. The server's reason wins on failure. */}
            <AuthPageHeading title={errorCopy.title} subtitle={error} />
          </div>

          <div className="space-y-4">
            <Button className="w-full" onClick={() => navigate(backTo ?? flowTo('/login'), { replace: true })}>
              {t('common.actions.backToSignIn')}
            </Button>
          </div>
        </div>
      </LoginLayout>
    )
  }

  // The same splash every other transition uses — only the message changes.
  return <AppLoadingScreen branding={currentTenant?.branding} message={loadingCopy.title} />
}
