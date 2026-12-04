import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import LoginLayout from '@/components/layout/LoginLayout'
import AuthPageHeading from '@/components/auth/AuthPageHeading'
import { Button } from '@/components/ui/button'
import { fetchClientName, oauthEndSessionURL } from '@/services/api/oauth'
import { useTenant } from '@/hooks/useTenant'

export default function OAuthEndSessionPage() {
  const { currentTenant } = useTenant()
  const navigate = useNavigate()
  // Without an id_token_hint nothing proves the relying party asked for this
  // logout, so the user confirms it first (RP-Initiated Logout 1.0 §2, as
  // Keycloak does). With a hint, sign out straight away.
  const [confirmed, setConfirmed] = useState(() => new URLSearchParams(window.location.search).has('id_token_hint'))
  // Name the app that asked, when it identified itself (UIX-105).
  const clientId = new URLSearchParams(window.location.search).get('client_id')
  const { data: clientName } = useQuery({
    queryKey: ['client-name', clientId],
    queryFn: () => fetchClientName(clientId!),
    enabled: Boolean(clientId) && !confirmed,
    retry: false,
  })

  useEffect(() => {
    if (confirmed) window.location.assign(oauthEndSessionURL(window.location.search))
  }, [confirmed])

  if (!confirmed) {
    return (
      <LoginLayout branding={currentTenant?.branding}>
        <div className="space-y-6">
          <AuthPageHeading title="Sign out?" subtitle={`${clientName || 'An application'} asked to sign you out of your account.`} />
          <div className="space-y-3">
            <Button className="w-full" onClick={() => setConfirmed(true)}>
              Sign out
            </Button>
            <Button className="w-full" variant="outline" onClick={() => navigate('/', { replace: true })}>
              Stay signed in
            </Button>
          </div>
        </div>
      </LoginLayout>
    )
  }

  // The same splash every other transition uses — only the message changes.
  return <AppLoadingScreen branding={currentTenant?.branding} message="Signing out" />
}
