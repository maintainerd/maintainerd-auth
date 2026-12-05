import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useConsoleSignIn } from '@/hooks/useConsoleSignIn'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'

export function ConsoleOAuthRedirect({ returnTo }: { returnTo: string }) {
  const { canStart, start, trySilent } = useConsoleSignIn()
  const startedRef = useRef(false)
  const { t } = useTranslation()

  useEffect(() => {
    if (startedRef.current || !canStart) return
    startedRef.current = true

    const run = async () => {
      const silent = await trySilent(returnTo)
      if (silent) {
        // Reload the protected URL so bootstrap reads the freshly stored token.
        window.location.replace(returnTo || window.location.href)
        return
      }
      await start(returnTo)
    }
    run().catch((error) => {
        console.error('[console-oauth] failed to start hosted identity OAuth flow', error)
        window.location.replace('/service-unavailable')
      })
  }, [canStart, start, trySilent, returnTo])

  return <AppLoadingScreen message={t('components.oauthRedirect.redirecting')} />
}
