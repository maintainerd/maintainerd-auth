import { useEffect } from 'react'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { oauthEndSessionURL } from '@/services/api/oauth'
import { useTenant } from '@/hooks/useTenant'

export default function OAuthEndSessionPage() {
  const { currentTenant } = useTenant()

  useEffect(() => {
    window.location.assign(oauthEndSessionURL(window.location.search))
  }, [])

  // The same splash every other transition uses — only the message changes.
  return <AppLoadingScreen branding={currentTenant?.branding} message="Signing out" />
}
