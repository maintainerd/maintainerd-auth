import { useEffect, useLayoutEffect, useRef, type ReactNode } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { bootAsync, resolveBootState } from '@/app/boot'
import { useAppDispatch, useAppSelector } from '@/store/hooks'
import { initializeTenantAsync } from '@/store/tenant/actions'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import ServiceUnavailablePage from '@/pages/service-unavailable/ServiceUnavailablePage'
import { RouteGuard } from './RouteGuard'
import { rememberPublicAuthContext } from '@/utils/clientContext'
import { applyBranding } from '@/utils/branding'
import { setLimitRedirectHandler } from '@/services/api/client'
import { useLocaleSync } from '@/i18n/useLocaleSync'

/**
 * The boot gate: starts the one boot sequence (app/boot.ts) on first load and
 * renders by its state. It is the only full-screen splash during boot; once
 * the app has booted, runtime gating is RouteGuard's, and it is instant.
 */
export function AppBootstrap({ children }: { children: ReactNode }) {
  const location = useLocation()
  const navigate = useNavigate()
  const dispatch = useAppDispatch()
  const tenant = useAppSelector((state) => state.tenant)
  const auth = useAppSelector((state) => state.auth)
  const bootKeyRef = useRef<string | null>(null)

  useLocaleSync()

  const boot = resolveBootState({ pathname: location.pathname, tenant, auth })
  const settled = boot.phase !== 'loading'

  // Tenant branding is a document-level concern: every auth route consumes the
  // same semantic CSS tokens, and cleanup prevents one tenant's theme leaking
  // into the next tenant after an in-app context switch.
  useLayoutEffect(() => {
    return applyBranding(tenant.currentTenant?.branding)
  }, [tenant.currentTenant?.branding])

  // Service-level states only (maintenance, suspended tenant): the module-level
  // axios interceptor cannot navigate, so it calls this. Request throttles and
  // lockouts are shown inline by the form (UIX-107). Registered once boot has
  // settled; a state seen during boot is replayed on registration.
  useEffect(() => {
    if (!settled) return
    setLimitRedirectHandler((kind) => {
      navigate(kind === 'tenant_unavailable' ? '/tenant-unavailable' : '/service-unavailable', { replace: true })
    })
    return () => setLimitRedirectHandler(null)
  }, [navigate, settled])

  // Boot once. An explicit OAuth client_id is passed only so the backend can
  // pick a client-attached theme; the tenant always comes from the full host.
  // A later client_id in the URL re-resolves the tenant's branding for it.
  useEffect(() => {
    const clientId = new URLSearchParams(location.search).get('client_id')?.trim() || undefined
    // Persist the URL client_id (side-effect) for later same-session calls.
    rememberPublicAuthContext(location.search)
    const key = clientId ?? ''
    if (bootKeyRef.current === key) return
    const first = bootKeyRef.current === null
    bootKeyRef.current = key
    if (first) void dispatch(bootAsync(clientId))
    else void dispatch(initializeTenantAsync({ clientId }))
  }, [dispatch, location.search])

  if (boot.phase === 'loading') return <AppLoadingScreen />
  if (boot.phase === 'service-unavailable') return <ServiceUnavailablePage />
  return <RouteGuard>{children}</RouteGuard>
}

