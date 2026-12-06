import { useEffect, useRef, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { AlertCircle, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import LoginLayout from '@/components/layout/LoginLayout'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { Button } from '@maintainerd/maintainerd-ui'
import { useTenant } from '@/hooks/useTenant'
import { useAuth } from '@/hooks/useAuth'
import { useAuthorizeOAuth, useOAuthStepUp } from '@/hooks/useOAuth'
import type { OAuthAuthorizeResult } from '@/services/api/oauth/types'
import { BROKER_HINT_PARAMS, brokerHintFromParams, normalizeOAuthAuthorizeSearch, oauthLoginRoute, withRequestId } from '@/utils/oauthRedirect'
import { buildFirstPartyBrokerAuthorizeUrl } from '@/utils/oauthFlow'
import { ApiError, errorCode as codeOf, errorCopy as copyFor } from '@/services/api/errors'
import AuthPageHeading from '@/components/auth/AuthPageHeading'
import { useLoginPageCopy } from '@/hooks/useLoginPageCopy'
import { useFlowLink } from '@/utils/flowContext'

// prompt=login on the login URL makes the guard render the form over a live
// session (utils/postAuthRoute loginMustRender).
function withForcedLogin(loginRoute: string): string {
  const [pathname, query = ''] = loginRoute.split('?')
  const params = new URLSearchParams(query)
  params.set('prompt', 'login')
  return `${pathname}?${params.toString()}`
}

export default function OAuthAuthorizePage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const { t } = useTranslation()
  const flowTo = useFlowLink()
  const { currentTenant, defaultClient, isLoading: tenantLoading } = useTenant()
  const { isAuthenticated } = useAuth()
  const { mutateAsync: authorizeOAuth } = useAuthorizeOAuth()
  const { mutateAsync: requestStepUp } = useOAuthStepUp()
  const [error, setError] = useState<string | null>(null)
  // The relying party or tenant requires a second factor and the user did not
  // complete one (cancelled, or has none enrolled): offer enrolment, not a code.
  const [stepUpUnavailable, setStepUpUnavailable] = useState(false)
  const [attempt, setAttempt] = useState(0)
  // Guard keyed on the processed query, NOT a one-shot boolean. This page can
  // navigate to ITSELF with a new query (the downstream broker orchestration
  // redirects /oauth/authorize?client_id=console&idp_hint=… →
  // /authorize?client_id=<surface>&idp_hint=…), and React keeps the same
  // component instance across that same-route navigation. A one-shot boolean
  // would run only for the first query and leave the second stuck on the
  // spinner. Keying on the query re-runs for a genuinely new request while
  // still de-duping React 18 StrictMode's double-invoke (identical query).
  const processedSearchRef = useRef<string | null>(null)
  const loadingCopy = useLoginPageCopy('oauth-authorize-loading')
  const errorCopy = useLoginPageCopy('oauth-authorize-error')

  useEffect(() => {
    // Wait for the tenant bootstrap before running: we must know our own surface
    // client id to tell a downstream broker request (console → identity) apart
    // from a first-party one, and acting before it resolves would misroute the
    // very case this page needs to special-case.
    if (tenantLoading) return
    const currentSearch = `${attempt}:${searchParams.toString()}`
    if (processedSearchRef.current === currentSearch) return
    processedSearchRef.current = currentSearch

    // Defined inside the effect so it closes over the query for THIS run (the
    // effect may run again if the page navigates to itself with a new query).
    const postSilentResult = (message: { redirect_uri?: string; error?: string }): boolean => {
      if (searchParams.get('prompt') !== 'none' || window.parent === window) return false
      const redirectURI = searchParams.get('redirect_uri')
      if (!redirectURI) return false
      try {
        const targetOrigin = new URL(redirectURI).origin
        window.parent.postMessage({
          type: 'maintainerd:oauth:silent',
          state: searchParams.get('state') || '',
          ...message,
        }, targetOrigin)
        return true
      } catch {
        return false
      }
    }

    // Strip external-provider hints from a query string. Used to continue the
    // downstream authorize once the identity session exists, so the backend
    // issues the code from that session instead of starting a fresh broker leg.
    const withoutBrokerHints = (search: string): string => {
      const params = new URLSearchParams(search)
      for (const key of BROKER_HINT_PARAMS) params.delete(key)
      return params.toString()
    }

    async function run() {
      try {
        const brokerHint = brokerHintFromParams(searchParams)
        const requestedClient = searchParams.get('client_id') || ''
        const surfaceClient = defaultClient?.client_id || ''
        // prompt=none is a SILENT check (hidden iframe): it must never trigger
        // interactive UI. The normal path below already handles idp_hint+prompt=none
        // correctly (backend returns interaction_required, delivered to the parent
        // via postSilentResult), so the orchestration — which would redirect the
        // iframe to the external provider — must not run for it.
        const isSilent = searchParams.get('prompt') === 'none'
        // A DOWNSTREAM app (e.g. the console) sent the user here to authenticate
        // via an external provider. Brokering directly for that client only
        // authenticates the downstream app — the identity app (the IdP) is left
        // without a session on its own host, so SSO to the next app would prompt
        // again. Instead: ensure the identity session first (via our OWN
        // first-party broker login), THEN resume this authorize from that session
        // — mirroring how password login already establishes the IdP session
        // before issuing the downstream code. Flow B (this IS the surface client)
        // and non-broker requests fall through to the normal path unchanged.
        if (!isSilent && brokerHint && surfaceClient && requestedClient && requestedClient !== surfaceClient) {
          // Same-origin authorize URL to resume afterwards, with the hint removed.
          const continueTo = `${window.location.pathname}?${withoutBrokerHints(window.location.search)}`
          // If the user already has an identity session, the hint-stripped
          // authorize issues the downstream code straight away (no external
          // round-trip). Otherwise it reports login_required and we broker.
          try {
            const direct = await authorizeOAuth(withoutBrokerHints(searchParams.toString()))
            if (direct.redirect_uri) {
              if (postSilentResult({ redirect_uri: direct.redirect_uri })) return
              window.location.assign(direct.redirect_uri)
              return
            }
            if (direct.consent_challenge) {
              if (postSilentResult({ error: 'consent_required' })) return
              navigate(`/oauth/consent/${encodeURIComponent(direct.consent_challenge)}`, { replace: true })
              return
            }
          } catch (probeErr) {
            if (codeOf(probeErr) !== 'login_required') throw probeErr
            const authorizeURL = await buildFirstPartyBrokerAuthorizeUrl({
              clientId: surfaceClient,
              idpHint: brokerHint,
              continueTo,
            })
            navigate(authorizeURL, { replace: true })
            return
          }
        }

        const query = normalizeOAuthAuthorizeSearch(searchParams.toString())
        const finish = (result: OAuthAuthorizeResult) => {
          if (result.redirect_uri) {
            if (postSilentResult({ redirect_uri: result.redirect_uri })) return
            window.location.assign(result.redirect_uri)
            return
          }
          if (result.consent_challenge) {
            if (postSilentResult({ error: 'consent_required' })) return
            navigate(`/oauth/consent/${encodeURIComponent(result.consent_challenge)}`, { replace: true })
            return
          }
          setError(i18n.t('oauth.authorize.cannotContinue'))
        }
        try {
          finish(await authorizeOAuth(query))
        } catch (err) {
          // acr_values / a step-up client: prove a second factor in place, then
          // retry once on the elevated session cookie (UIX-103, UIX-114).
          // Never for a silent check.
          if (isSilent || codeOf(err) !== 'step_up_required') throw err
          try {
            await requestStepUp()
          } catch {
            setStepUpUnavailable(true)
            return
          }
          finish(await authorizeOAuth(query))
        }
      } catch (err) {
        const errorCode = codeOf(err) ?? 'authorization_failed'
        if (postSilentResult({ error: errorCode })) return
        if (errorCode === 'login_required') {
          // Industry-standard server-handle continuation: the backend persists
          // the authorize request and returns an opaque, single-use request_id.
          // Carry it into the interactive-step URL for ALL paths (signup AND
          // login) so the flow resumes via /oauth/authorize/continue. The legacy
          // sessionStorage return-to (set by oauthLoginRoute) remains as a
          // defensive fallback when the backend returns no handle.
          const requestId = err instanceof ApiError ? err.requestId : undefined
          const screenHint = searchParams.get('screen_hint')
          if (screenHint === 'signup' && requestId) {
            const params = new URLSearchParams(searchParams.toString())
            params.set('request_id', requestId)
            navigate({ pathname: '/register', search: params.toString() }, { replace: true })
            return
          }
          // A pushed (PAR) request's ui_locales is not on this URL; the server
          // returns it with login_required so the login page keeps the language.
          const search = new URLSearchParams(window.location.search)
          if (err instanceof ApiError && err.uiLocales && !search.has('ui_locales')) search.set('ui_locales', err.uiLocales)
          const loginRoute = oauthLoginRoute(window.location.pathname, `?${search.toString()}`)
          // A live session answered login_required (max_age, or a session the
          // RP will not accept): the form must render over it, or the guard
          // sends the browser straight back here in a loop (UIX-103).
          navigate(withRequestId(isAuthenticated ? withForcedLogin(loginRoute) : loginRoute, requestId), { replace: true })
          return
        }
        // Never a bare code: the copy for the code, the server's explanation,
        // and a reference support can look up.
        const reference = err instanceof ApiError && err.requestId ? err.requestId : ''
        const copy = copyFor(codeOf(err))
        const detail = err instanceof Error && err.message && err.message !== copy ? err.message : ''
        const summary = copy && detail
          ? i18n.t('oauth.authorize.errorWithDetail', { copy, detail })
          : copy || detail || i18n.t('loginPages.oauth-authorize-error.subtitle')
        setError(reference ? i18n.t('oauth.authorize.errorWithReference', { message: summary, reference }) : summary)
      }
    }

    run()
  }, [navigate, searchParams, tenantLoading, defaultClient, isAuthenticated, attempt, authorizeOAuth, requestStepUp])

  if (stepUpUnavailable) {
    return (
      <LoginLayout branding={currentTenant?.branding}>
        <div className="space-y-6" role="alert" aria-live="polite">
          <div className="space-y-3">
            <div className="flex justify-center">
              <div className="flex size-14 items-center justify-center rounded-full bg-primary/10">
                <ShieldCheck className="size-7 text-primary" />
              </div>
            </div>
            <AuthPageHeading
              title={t('oauth.authorize.stepUpTitle')}
              subtitle={t('oauth.authorize.stepUpSubtitle')}
            />
          </div>

          <div className="space-y-4">
            <Button className="w-full" onClick={() => { setStepUpUnavailable(false); setAttempt((n) => n + 1) }}>
              {t('common.actions.tryAgain')}
            </Button>
            <Button variant="outline" className="w-full" onClick={() => navigate('/account/mfa')}>
              {t('oauth.authorize.setUpMfa')}
            </Button>
          </div>
        </div>
      </LoginLayout>
    )
  }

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
            {/* The server's failure reason is more useful than the branded
                subtitle, so it takes precedence when present. */}
            <AuthPageHeading title={errorCopy.title} subtitle={error} />
          </div>

          <div className="space-y-4">
            <Button className="w-full" onClick={() => navigate(flowTo('/login'), { replace: true })}>
              {t('common.actions.backToSignIn')}
            </Button>
          </div>
        </div>
      </LoginLayout>
    )
  }

  // The same splash every other transition uses — only the message changes —
  // so moving from the bootstrap splash to authorizing never swaps designs.
  return <AppLoadingScreen branding={currentTenant?.branding} message={loadingCopy.title} />
}
