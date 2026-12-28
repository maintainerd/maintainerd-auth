import { useEffect, type ReactNode } from 'react'
import { Navigate, useLocation, useMatches } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { authStatusOf, isSetupPath, markTenantUnavailable, resolveBootState, sessionQuery, tenantQuery, unfinishedSetupQuery, useReportBootVerdict } from '@/app/boot'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { API_CONFIG } from '@/services/api/config'
import { onTenantUnavailable } from '@/services/api/errors'
import TenantUnavailablePage from '@/pages/tenant-unavailable/TenantUnavailablePage'
import ServiceUnavailablePage from '@/pages/service-unavailable/ServiceUnavailablePage'
import { accessOf, isPublicAccess } from '@/utils/postAuthRoute'
import { RouteGuard } from './RouteGuard'

/**
 * The boot gate: runs the one boot sequence (app/boot.ts) on first load, the
 * tenant query and then the session query, and renders by its state. It is the
 * only full-screen splash during boot; once the app has booted, runtime gating
 * is RouteGuard's, and it is instant.
 */
export function AppBootstrap({ children }: { children: ReactNode }) {
  const { pathname } = useLocation()
  const access = accessOf(useMatches())
  const queryClient = useQueryClient()
  // The wizard runs before any tenant exists.
  const setup = isSetupPath(pathname)
  const tenant = useQuery({ ...tenantQuery, enabled: !setup })
  // Last, so a settled session verdict means the whole sequence has finished.
  const session = useQuery({ ...sessionQuery, enabled: setup || tenant.isSuccess })
  const status = authStatusOf(session)
  // Only an anonymous visitor can be somebody who has not finished the wizard.
  const mayBeUnfinished = !setup && status === 'anonymous' && tenant.data?.currentTenant?.is_system === true
  const unfinished = useQuery({ ...unfinishedSetupQuery, enabled: mayBeUnfinished })

  // Any response saying the tenant is suspended, inactive or in maintenance,
  // at boot or mid-session (UIX-005). Subscribed before the first request.
  useEffect(() => onTenantUnavailable((code) => markTenantUnavailable(queryClient, code)), [queryClient])

  const boot = resolveBootState({
    pathname,
    isPublic: isPublicAccess(access),
    tenant: tenant.data,
    auth: { status: mayBeUnfinished && unfinished.isPending ? 'unknown' : status },
    unfinishedSetup: mayBeUnfinished ? unfinished.data : null,
    identityFallback: API_CONFIG.IDENTITY_BASE_URL,
  })
  useReportBootVerdict(boot.phase)

  switch (boot.phase) {
    case 'loading':
      return <AppLoadingScreen />
    case 'setup-required':
      return <Navigate to={boot.route} replace />
    case 'tenant-unavailable':
      return <TenantUnavailablePage code={boot.code} />
    case 'service-unavailable':
      return <ServiceUnavailablePage />
    case 'misconfigured':
      return <ServiceUnavailablePage reason="misconfigured" />
    case 'unknown-address':
      return <ServiceUnavailablePage reason="unknownAddress" />
    default:
      return <RouteGuard>{children}</RouteGuard>
  }
}
