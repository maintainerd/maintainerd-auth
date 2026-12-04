import { useEffect, useRef, type ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { bootAsync, resolveBootState } from '@/app/boot'
import { useAppDispatch, useAppSelector } from '@/store/hooks'
import { tenantUnavailable } from '@/store/tenant/reducers'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { API_CONFIG } from '@/services/api/config'
import { setBootstrapSettled } from '@/services/api/client'
import { onTenantUnavailable } from '@/services/api/errors'
import TenantUnavailablePage from '@/pages/tenant-unavailable/TenantUnavailablePage'
import ServiceUnavailablePage from '@/pages/service-unavailable/ServiceUnavailablePage'
import { RouteGuard } from './RouteGuard'

/**
 * The boot gate: starts the one boot sequence (app/boot.ts) on first load and
 * renders by its state. It is the only full-screen splash during boot; once
 * the app has booted, runtime gating is RouteGuard's, and it is instant.
 */
export function AppBootstrap({ children }: { children: ReactNode }) {
  const { pathname } = useLocation()
  const dispatch = useAppDispatch()
  const tenant = useAppSelector((state) => state.tenant)
  const auth = useAppSelector((state) => state.auth)
  const startedRef = useRef(false)

  // Any response saying the tenant is suspended, inactive or in maintenance —
  // at boot or mid-session (UIX-005). Subscribed before the first request.
  useEffect(() => onTenantUnavailable((code) => dispatch(tenantUnavailable(code))), [dispatch])

  useEffect(() => {
    if (startedRef.current) return
    startedRef.current = true
    void dispatch(bootAsync(pathname))
  }, [dispatch, pathname])

  const boot = resolveBootState({ pathname, tenant, auth, identityFallback: API_CONFIG.IDENTITY_BASE_URL })
  const settled = boot.phase === 'ready' || boot.phase === 'anonymous'

  // Tell the API layer the verdict is in. Until then the axios interceptor must
  // not navigate on a 401: during boot that is the expected answer for a
  // signed-out visitor, and acting on it raced this gate into a reload loop.
  useEffect(() => {
    if (settled) setBootstrapSettled(boot.phase === 'ready')
  }, [settled, boot.phase])

  switch (boot.phase) {
    case 'loading':
      return <AppLoadingScreen branding={tenant.currentTenant?.branding} />
    case 'setup-required':
      return <Navigate to={boot.route} replace />
    case 'tenant-unavailable':
      return <TenantUnavailablePage code={boot.code} />
    case 'service-unavailable':
      return <ServiceUnavailablePage />
    case 'misconfigured':
      return <ServiceUnavailablePage misconfigured />
    default:
      return <RouteGuard>{children}</RouteGuard>
  }
}
