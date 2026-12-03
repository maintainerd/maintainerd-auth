import { describe, it, expect, vi } from 'vitest'
import { act, screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/utils'
import { reportTenantUnavailable } from '@/services/api/errors'
import { AppBootstrap } from './AppBootstrap'

vi.mock('@/hooks/useAuth', () => ({
  useAuth: () => ({ initializeAuth: vi.fn().mockResolvedValue(undefined), isInitialized: true, status: 'error', isAuthenticated: false }),
}))
vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({ initializeFromHost: vi.fn().mockResolvedValue(undefined), currentTenant: { name: 'acme' }, error: null }),
}))
vi.mock('./RouteGuard', () => ({ RouteGuard: () => <div>route tree</div> }))

describe('AppBootstrap (UIX-005)', () => {
  it('a tenant_unavailable answer shows the tenant-unavailable screen instead of the app or a sign-in', async () => {
    renderWithProviders(<AppBootstrap><div>app</div></AppBootstrap>, { route: '/dashboard' })
    act(() => reportTenantUnavailable('tenant_unavailable'))
    expect(await screen.findByRole('heading', { name: 'This tenant is unavailable' })).toBeInTheDocument()
    expect(screen.queryByText('route tree')).not.toBeInTheDocument()
  })

  it('maintenance mode gets its own copy', async () => {
    renderWithProviders(<AppBootstrap><div>app</div></AppBootstrap>, { route: '/dashboard' })
    act(() => reportTenantUnavailable('maintenance_mode'))
    expect(await screen.findByRole('heading', { name: 'Down for maintenance' })).toBeInTheDocument()
  })
})
