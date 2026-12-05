import { describe, it, expect, vi, beforeEach } from 'vitest'
import { act, screen, waitFor } from '@testing-library/react'
import { createTestQueryClient, renderWithProviders } from '@/test/utils'
import { reportTenantUnavailable } from '@/services/api/errors'
import { bootKeys } from '@/app/boot'
import { AppBootstrap } from './AppBootstrap'

const boot = vi.hoisted(() => ({ calls: [] as string[], tenant: () => new Promise<never>(() => {}) as Promise<unknown> }))

vi.mock('@/services/api/tenants', () => ({
  fetchTenantBootstrap: () => {
    boot.calls.push('tenant')
    return boot.tenant()
  },
}))
vi.mock('@/services', () => ({
  validateAuthentication: () => {
    boot.calls.push('session')
    return Promise.resolve(null)
  },
}))
vi.mock('./RouteGuard', () => ({ RouteGuard: () => <div>route tree</div> }))

const tenantBootstrap = {
  tenant: { tenant_id: 't-1', name: 'acme', display_name: 'Acme', description: '', status: 'active', is_system: false },
  surface: 'console',
  identity_url: 'https://acme.identity.test',
  console_url: 'https://acme.console.test',
}

beforeEach(() => {
  boot.calls = []
  boot.tenant = () => new Promise<never>(() => {})
})

describe('AppBootstrap (UIX-005)', () => {
  it('a tenant_unavailable answer shows the tenant-unavailable screen instead of the app or a sign-in', async () => {
    renderWithProviders(<AppBootstrap><div>app</div></AppBootstrap>, { route: '/dashboard' })
    expect(screen.getByText('route tree')).toBeInTheDocument()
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

describe('AppBootstrap (UIX-011, UIX-110)', () => {
  it('shows only the splash while the tenant is resolving, and asks for no session yet', () => {
    renderWithProviders(<AppBootstrap><div>app</div></AppBootstrap>, { route: '/dashboard', queryClient: createTestQueryClient(null) })
    expect(screen.getByRole('status')).toBeInTheDocument()
    expect(screen.queryByText('route tree')).not.toBeInTheDocument()
    expect(boot.calls).toEqual(['tenant'])
  })

  it('resolves the tenant, then the session, and keeps both in the query cache', async () => {
    boot.tenant = () => Promise.resolve(tenantBootstrap)
    const queryClient = createTestQueryClient(null)
    renderWithProviders(<AppBootstrap><div>app</div></AppBootstrap>, { route: '/dashboard', queryClient })

    expect(await screen.findByText('route tree')).toBeInTheDocument()
    expect(boot.calls).toEqual(['tenant', 'session'])
    expect(queryClient.getQueryData(bootKeys.tenant)).toMatchObject({ currentTenant: { name: 'acme' }, identityUrl: 'https://acme.identity.test' })
    expect(queryClient.getQueryData(bootKeys.session)).toBeNull()
  })

  it('the setup wizard boots without a tenant lookup', async () => {
    renderWithProviders(<AppBootstrap><div>app</div></AppBootstrap>, { route: '/setup/tenant', queryClient: createTestQueryClient(null) })
    await waitFor(() => expect(screen.getByText('route tree')).toBeInTheDocument())
    expect(boot.calls).toEqual(['session'])
  })
})
