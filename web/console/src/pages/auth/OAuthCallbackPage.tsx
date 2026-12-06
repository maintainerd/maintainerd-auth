import { useEffect, useRef, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { AlertCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { ParseKeys } from 'i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import LoginLayout from '@/components/layout/LoginLayout'
import { useAuth } from '@/hooks/useAuth'
import { useConsoleSignIn } from '@/hooks/useConsoleSignIn'
import { useTenant } from '@/hooks/useTenant'
import { consumePendingOAuthFlow, discardPendingOAuthFlow, safeReturnTo } from '@/utils/oauthFlow'
import { resolvePostAuthRoute } from '@/utils/postAuthRoute'

// Short, actionable copy per RFC 6749 / OIDC authorization error (UIX-005).
const CALLBACK_ERRORS: Record<string, ParseKeys> = {
  access_denied: 'status.oauthCallback.errors.accessDenied',
  login_required: 'status.oauthCallback.errors.loginRequired',
  interaction_required: 'status.oauthCallback.errors.interactionRequired',
  consent_required: 'status.oauthCallback.errors.consentRequired',
  invalid_request: 'status.oauthCallback.errors.invalidRequest',
  unauthorized_client: 'status.oauthCallback.errors.unauthorizedClient',
  server_error: 'status.oauthCallback.errors.serverError',
  temporarily_unavailable: 'status.oauthCallback.errors.temporarilyUnavailable',
}

interface CallbackFailure {
  message: string
  /** The server's error_description; rendered as text, never as HTML. */
  detail?: string
  /** The failed flow's own return path; "Try again" resumes it (TST-022 case 4). */
  returnTo?: string
}

const OAuthCallbackPage = () => {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [searchParams] = useSearchParams()
  const { refreshAccount } = useAuth()
  const { currentTenant } = useTenant()
  const { canStart, start, exchangeCode } = useConsoleSignIn()
  const [failure, setFailure] = useState<CallbackFailure | null>(null)
  const [retrying, setRetrying] = useState(false)
  // The exchange is single-use: consumePendingOAuthFlow removes the stashed
  // flow, so a second invocation (StrictMode, or any dep change) finds nothing
  // and reports failure — which flashed an error while the first exchange was
  // still in flight. Identity's callback already guards this way.
  const startedRef = useRef(false)

  useEffect(() => {
    if (startedRef.current) return
    startedRef.current = true

    let flowReturnTo: string | undefined
    const run = async () => {
      const error = searchParams.get('error')
      const code = searchParams.get('code')
      const state = searchParams.get('state')

      // The authorization server sent an error back (OAU-013): the pending flow
      // is spent, so clear it and say what happened.
      if (error) {
        const flow = state ? discardPendingOAuthFlow(state) : null
        setFailure({
          message: t(CALLBACK_ERRORS[error] ?? 'status.oauthCallback.incomplete'),
          detail: searchParams.get('error_description') ?? undefined,
          returnTo: safeReturnTo(flow?.returnTo) ?? undefined,
        })
        return
      }

      if (!code || !state) {
        setFailure({ message: t('status.oauthCallback.incomplete') })
        return
      }

      const flow = consumePendingOAuthFlow(state)
      if (!flow) {
        setFailure({ message: t('status.oauthCallback.expired') })
        return
      }

      flowReturnTo = safeReturnTo(flow.returnTo) ?? undefined
      await exchangeCode({
        clientId: flow.clientId,
        code,
        redirectUri: flow.redirectUri,
        codeVerifier: flow.codeVerifier,
      })

      await refreshAccount()
      // Safe: flow came from sessionStorage only when its stored state matched (the OAuth CSRF check); returnTo passes safeReturnTo.
      navigate(safeReturnTo(flow.returnTo) || resolvePostAuthRoute(), { replace: true })
    }

    run().catch((error: unknown) => {
      console.error('[console-oauth] failed to exchange authorization code for token', error)
      setFailure({
        message: t('status.oauthCallback.incomplete'),
        detail: error instanceof Error ? error.message : undefined,
        returnTo: flowReturnTo,
      })
    })
  }, [exchangeCode, navigate, refreshAccount, searchParams, t])

  if (!failure) {
    return <AppLoadingScreen message={t('status.oauthCallback.completing')} />
  }

  const retry = async () => {
    if (!canStart) {
      navigate('/login', { replace: true })
      return
    }
    setRetrying(true)
    try {
      await start(failure.returnTo)
    } catch {
      setRetrying(false)
      navigate('/login', { replace: true })
    }
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <StatusMessage alert icon={AlertCircle} title={failure.message} description={failure.detail}>
        <Button onClick={retry} loading={retrying} loadingText={t('status.common.redirecting')}>
          {t('common.actions.tryAgain')}
        </Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default OAuthCallbackPage
