/**
 * The console's hosted-identity sign-in (UIX-014): starting the authorization
 * code + PKCE flow, the silent `prompt=none` attempt, and the code exchange on
 * the callback. The tenant's console client and identity origin come from the
 * boot (useTenant), so pages never assemble the options themselves.
 */
import { useCallback } from 'react'
import { useTenant } from '@/hooks/useTenant'
import { exchangeAuthorizationCode, startConsoleOAuthLogin, tryConsoleSilentOAuthLogin } from '@/services/api/oauth'

export function useConsoleSignIn() {
  const { currentTenant, consoleClient, identityUrl } = useTenant()
  // The tenant hint is the tenant `name`; the system tenant carries its own name too.
  const tenantId = currentTenant?.name
  const clientId = consoleClient?.client_id

  const optionsFor = useCallback(
    (returnTo?: string) => {
      if (!tenantId) throw new Error('No tenant resolved; cannot start the console sign-in')
      return { tenantId, clientId, identityUrl: identityUrl ?? undefined, returnTo }
    },
    [tenantId, clientId, identityUrl],
  )

  /** Navigates to the hosted sign-in. Rejects when it cannot be started. */
  const start = useCallback((returnTo?: string) => startConsoleOAuthLogin(optionsFor(returnTo)), [optionsFor])

  /** Resolves true when an existing SSO session signed the console in without a page. */
  const trySilent = useCallback((returnTo: string) => tryConsoleSilentOAuthLogin(optionsFor(returnTo)), [optionsFor])

  return { canStart: Boolean(tenantId), start, trySilent, exchangeCode: exchangeAuthorizationCode }
}
