import { useEffect, useRef, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { AlertCircle } from 'lucide-react'
import { Button } from '@/components/ui/button'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import LoginLayout from '@/components/layout/LoginLayout'
import { useAuth } from '@/hooks/useAuth'
import { useTenant } from '@/hooks/useTenant'
import { exchangeAuthorizationCode, startConsoleOAuthLogin } from '@/services/api/oauth'
import { consumePendingOAuthFlow, discardPendingOAuthFlow, safeReturnTo } from '@/utils/oauthFlow'
import { resolvePostAuthRoute } from '@/utils/postAuthRoute'

// Short, actionable copy per RFC 6749 / OIDC authorization error (UIX-005).
const CALLBACK_ERRORS: Record<string, string> = {
  access_denied: 'Sign-in was cancelled.',
  login_required: 'You need to sign in again.',
  interaction_required: 'Sign-in needs your input. Try again to continue.',
  consent_required: 'Sign-in needs your consent. Try again to continue.',
  invalid_request: 'The sign-in request was not valid.',
  unauthorized_client: 'This console is not allowed to sign in this way. Contact your administrator.',
  server_error: 'The sign-in service ran into a problem.',
  temporarily_unavailable: 'The sign-in service is busy. Try again in a moment.',
}

interface CallbackFailure {
  message: string
  /** The server's error_description; rendered as text, never as HTML. */
  detail?: string
}

const OAuthCallbackPage = () => {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { refreshAccount } = useAuth()
  const { currentTenant, consoleClient, identityUrl } = useTenant()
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

    const run = async () => {
      const error = searchParams.get('error')
      const code = searchParams.get('code')
      const state = searchParams.get('state')

      // The authorization server sent an error back (OAU-013): the pending flow
      // is spent, so clear it and say what happened.
      if (error) {
        if (state) discardPendingOAuthFlow(state)
        setFailure({
          message: CALLBACK_ERRORS[error] ?? 'Sign-in did not complete.',
          detail: searchParams.get('error_description') ?? undefined,
        })
        return
      }

      if (!code || !state) {
        setFailure({ message: 'Sign-in did not complete.' })
        return
      }

      const flow = consumePendingOAuthFlow(state)
      if (!flow) {
        setFailure({ message: 'This sign-in link has expired or was already used.' })
        return
      }

      await exchangeAuthorizationCode({
        clientId: flow.clientId,
        code,
        redirectUri: flow.redirectUri,
        codeVerifier: flow.codeVerifier,
      })

      await refreshAccount()
      navigate(safeReturnTo(flow.returnTo) || resolvePostAuthRoute(), { replace: true })
    }

    run().catch((error: unknown) => {
      console.error('[console-oauth] failed to exchange authorization code for token', error)
      setFailure({
        message: 'Sign-in did not complete.',
        detail: error instanceof Error ? error.message : undefined,
      })
    })
  }, [navigate, refreshAccount, searchParams])

  if (!failure) {
    return <AppLoadingScreen branding={currentTenant?.branding} message="Completing sign-in" />
  }

  const retry = async () => {
    if (!currentTenant?.name) {
      navigate('/login', { replace: true })
      return
    }
    setRetrying(true)
    try {
      await startConsoleOAuthLogin({
        tenantId: currentTenant.name,
        clientId: consoleClient?.client_id,
        identityUrl: identityUrl ?? undefined,
      })
    } catch {
      setRetrying(false)
      navigate('/login', { replace: true })
    }
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <div className="flex flex-col gap-8 text-center" role="alert">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-muted">
            <AlertCircle className="size-7 text-muted-foreground" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{failure.message}</h1>
          {failure.detail && <p className="max-w-xs text-sm text-muted-foreground">{failure.detail}</p>}
        </div>
        <Button className="w-full" onClick={retry} disabled={retrying}>
          {retrying ? 'Redirecting…' : 'Try again'}
        </Button>
      </div>
    </LoginLayout>
  )
}

export default OAuthCallbackPage
