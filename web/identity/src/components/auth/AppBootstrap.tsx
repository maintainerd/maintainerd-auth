import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { useLocation, useMatches, useNavigate } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { authStatusOf, checkSession, resolveBootState, routeLimitRedirects, sessionQuery, tenantQuery } from '@/app/boot'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import ServiceUnavailablePage from '@/pages/service-unavailable/ServiceUnavailablePage'
import { RouteGuard } from './RouteGuard'
import { rememberPageBackground } from '@maintainerd/auth-platform/lib/splash'
import { rememberPublicAuthContext } from '@/utils/clientContext'
import { applyBranding } from '@/utils/branding'
import { routeHandleOf } from '@/utils/postAuthRoute'
import { useTenant } from '@/hooks/useTenant'
import { useLocaleSync } from '@/i18n/useLocaleSync'

// The app whose theme a page shows: the one the URL names, or the one this
// sign-in started from. The profile, consent and verification steps carry only a
// request_id, and dropped the app's theme halfway (PLT-058). Account pages belong
// to the tenant.
const themeClientId = ({ pathname, search }: { pathname: string; search: string }) => {
  const { clientId } = rememberPublicAuthContext(search)
  if (/^\/account(\/|$)/.test(pathname)) return new URLSearchParams(search).get('client_id')?.trim() || undefined
  return clientId
}

/**
 * The boot gate: runs the one boot sequence (app/boot.ts) on first load, the
 * tenant query and then the session query, and renders by its state. It is the
 * only full-screen splash during boot; once the app has booted, runtime gating
 * is RouteGuard's, and it is instant.
 */
export function AppBootstrap({ children }: { children: ReactNode }) {
  const location = useLocation()
  const route = routeHandleOf(useMatches())
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  // An explicit OAuth client_id is passed only so the backend can pick a
  // client-attached theme; the tenant always comes from the full host.
  const [bootClientId] = useState(() => themeClientId(location))
  const tenant = useQuery(tenantQuery(bootClientId))
  // Last, so a settled session verdict means the whole sequence has finished.
  const session = useQuery({ ...sessionQuery, enabled: !tenant.isPending })
  const clientKeyRef = useRef(bootClientId ?? '')

  useLocaleSync()

  // The same tenant query, mapped once for the app.
  const { currentTenant } = useTenant()
  const boot = resolveBootState({ route, tenant: { currentTenant, error: tenant.error }, auth: { status: authStatusOf(session) } })
  const settled = boot.phase !== 'loading'
  const branding = currentTenant?.branding

  // Tenant branding is a document-level concern: every auth route consumes the
  // same semantic CSS tokens, and cleanup prevents one tenant's theme leaking
  // into the next tenant after an in-app context switch.
  useLayoutEffect(() => {
    const restore = applyBranding(branding)
    if (branding) rememberPageBackground()
    return restore
  }, [branding])

  // Service-level states only (maintenance, suspended tenant): the module-level
  // axios interceptor cannot navigate, so it calls this. Request throttles and
  // lockouts are shown inline by the form (UIX-107). Registered once boot has
  // settled; a state seen during boot is replayed on registration.
  useEffect(() => {
    if (!settled) return
    return routeLimitRedirects(navigate)
  }, [navigate, settled])

  // Coming back to a tab whose session ended in another one (UIX-356).
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible') void checkSession(queryClient)
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => document.removeEventListener('visibilitychange', onVisible)
  }, [queryClient])

  // Also persists the URL client_id for later same-session calls. Another app's
  // client_id re-resolves the tenant's branding for it, in place: the current
  // tenant keeps rendering meanwhile.
  useEffect(() => {
    const clientId = themeClientId({ pathname: location.pathname, search: location.search })
    if (clientKeyRef.current === (clientId ?? '')) return
    clientKeyRef.current = clientId ?? ''
    void queryClient.fetchQuery({ ...tenantQuery(clientId), staleTime: 0 }).catch(() => undefined)
  }, [queryClient, location.pathname, location.search])

  if (boot.phase === 'loading') return <AppLoadingScreen />
  if (boot.phase === 'service-unavailable') return <ServiceUnavailablePage />
  if (boot.phase === 'unknown-address') return <ServiceUnavailablePage unknownAddress />
  return <RouteGuard>{children}</RouteGuard>
}
