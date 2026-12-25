import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import LoginLayout from '@/components/layout/LoginLayout'
import AuthPageHeading from '@/components/auth/AuthPageHeading'
import { Button } from '@maintainerd/maintainerd-ui'
import { oauthEndSessionURL, useClientName, useEndOAuthSession } from '@/hooks/useOAuth'
import { useTenant } from '@/hooks/useTenant'
import { useAuth } from '@/hooks/useAuth'

export default function OAuthEndSessionPage() {
  const { t } = useTranslation()
  const { currentTenant } = useTenant()
  const navigate = useNavigate()
  const { isAuthenticated } = useAuth()
  // Without an id_token_hint nothing proves the relying party asked for this
  // logout, so the user confirms it first (RP-Initiated Logout 1.0 §2, as
  // Keycloak does). With a hint, sign out straight away. With no session there
  // is nothing to confirm (the console ends it before coming here); the server
  // still only follows a post_logout_redirect_uri registered for the client.
  const [confirmed, setConfirmed] = useState(
    () => !isAuthenticated || new URLSearchParams(window.location.search).has('id_token_hint'),
  )
  // Name the app that asked, when it identified itself (UIX-105).
  const clientId = new URLSearchParams(window.location.search).get('client_id')
  const { data: clientName } = useClientName(clientId, !confirmed)

  const { mutateAsync: endSession } = useEndOAuthSession()
  const started = useRef(false)

  // Asked with fetch, so a failing server is an error this app shows and not the
  // document the browser renders (UIX-252). Only the server names the next page.
  useEffect(() => {
    if (!confirmed || started.current) return
    started.current = true
    const { search } = window.location
    endSession(search).then(
      // No redirect_uri: front-channel logout, whose page only the server may render.
      ({ redirect_uri }) => window.location.assign(redirect_uri ?? oauthEndSessionURL(search)),
      () => {
        const query = new URLSearchParams({ error: 'server_error' })
        if (clientId) query.set('client_id', clientId)
        navigate(`/logout?${query}`, { replace: true })
      },
    )
  }, [confirmed, endSession, clientId, navigate])

  if (!confirmed) {
    return (
      <LoginLayout branding={currentTenant?.branding}>
        <div className="space-y-6">
          <AuthPageHeading
            title={t('oauth.endSession.title')}
            subtitle={clientName ? t('oauth.endSession.subtitleNamed', { client: clientName }) : t('oauth.endSession.subtitle')}
          />
          <div className="space-y-3">
            <Button className="w-full" onClick={() => setConfirmed(true)}>
              {t('common.actions.signOut')}
            </Button>
            <Button className="w-full" variant="outline" onClick={() => navigate('/', { replace: true })}>
              {t('oauth.endSession.stay')}
            </Button>
          </div>
        </div>
      </LoginLayout>
    )
  }

  // The same splash every other transition uses — only the message changes.
  return <AppLoadingScreen branding={currentTenant?.branding} message={t('loginPages.oauth-end-session.title')} />
}
