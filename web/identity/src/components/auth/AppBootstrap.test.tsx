import { act, render, screen, waitFor } from '@testing-library/react'
import { createMemoryRouter, matchRoutes, RouterProvider } from 'react-router-dom'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { bootKeys, type AuthStatus } from '@/app/boot'
import { routes } from '@/app/routes'
import type { TenantBootstrap } from '@/services/api/tenants/types'
import { routeHandleOf } from '@/utils/postAuthRoute'
import { AppBootstrap } from './AppBootstrap'

const services = vi.hoisted(() => ({ fetchTenantBootstrap: vi.fn(), validateAuthentication: vi.fn() }))
vi.mock('@/services', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/services')>()), ...services }))

// The language preference read by useLocaleSync.
vi.mock('@/services/api/account', () => ({ fetchUserSettings: vi.fn().mockResolvedValue({}) }))

vi.mock('./RouteGuard', () => ({
  RouteGuard: ({ children }: { children: React.ReactNode }) => children,
}))

const tenant = {
  tenant: { tenant_id: 't-1', name: 'acme', display_name: 'Acme', description: '', is_system: false },
  branding: {
    layout: 'centered',
    company_name: 'Acme',
    logo_label: 'Acme ID',
    show_logo_label: true,
    logo_url: '',
    favicon_url: '',
    support_url: '',
    privacy_policy_url: '',
    terms_of_service_url: '',
    metadata: {
      colors: {
        primary: '#7c3aed',
        appBackground: '#f5f3ff',
        cardBackground: '#ffffff',
        textPrimary: '#2e1065',
      },
      font: { family: 'Georgia, serif' },
      gradient: 'linear-gradient(180deg, #f5f3ff 0%, #ddd6fe 100%)',
    },
  },
} as unknown as TenantBootstrap

const never = () => new Promise<never>(() => {})

/**
 * Boots the gate at `route` with the real route table's handle for that path;
 * the boot requests answer as asked (an `unknown` session never answers).
 */
function renderAt(route: string, { status = 'authenticated', tenantError = null }: { status?: AuthStatus; tenantError?: string | null } = {}) {
  services.fetchTenantBootstrap.mockImplementation(() => (tenantError ? Promise.reject(new Error(tenantError)) : Promise.resolve(tenant)))
  services.validateAuthentication.mockImplementation(() => {
    if (status === 'unknown') return never()
    if (status === 'error') return Promise.reject(new Error('503'))
    return Promise.resolve(status === 'authenticated' ? { user_id: 'u-1' } : null)
  })
  const pathname = route.split('?')[0]
  const handle = routeHandleOf((matchRoutes(routes, pathname) ?? []).map((m) => ({ handle: m.route.handle })))
  const queryClient = createTestQueryClient()
  const router = createMemoryRouter(
    [{
      element: <AppBootstrap><div data-testid="route-tree">routes</div></AppBootstrap>,
      children: [{ path: '*', handle }],
    }],
    { initialEntries: [route] },
  )
  return {
    queryClient,
    router,
    ...render(
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    ),
  }
}

afterEach(() => {
  vi.clearAllMocks()
  document.documentElement.removeAttribute('style')
  sessionStorage.clear()
})

describe('AppBootstrap branding', () => {
  it('applies tenant branding to every hosted auth route and cleans it up on unmount', async () => {
    const { unmount } = renderAt('/login')

    expect(await screen.findByTestId('route-tree')).toBeInTheDocument()

    await waitFor(() => {
      const style = document.documentElement.style
      expect(style.getPropertyValue('--primary')).toBe('#7c3aed')
      expect(style.getPropertyValue('--background')).toBe('#f5f3ff')
      expect(style.getPropertyValue('--card')).toBe('#ffffff')
      expect(style.getPropertyValue('--foreground')).toBe('#2e1065')
      expect(style.getPropertyValue('--font-family')).toBe('Georgia, serif')
      expect(style.getPropertyValue('--auth-page-background')).toBe(
        'linear-gradient(180deg, #f5f3ff 0%, #ddd6fe 100%)',
      )
    })

    unmount()
    expect(document.documentElement.style.getPropertyValue('--primary')).toBe('')
    expect(document.documentElement.style.getPropertyValue('--auth-page-background')).toBe('')
  })

  it('boots once, passing the URL client_id, then reads the session', async () => {
    const { queryClient } = renderAt('/oauth/authorize?client_id=client-abc')

    expect(await screen.findByTestId('route-tree')).toBeInTheDocument()
    expect(services.fetchTenantBootstrap).toHaveBeenCalledTimes(1)
    expect(services.fetchTenantBootstrap).toHaveBeenCalledWith(window.location.host, 'client-abc')
    expect(services.validateAuthentication).toHaveBeenCalledTimes(1)
    expect(services.fetchTenantBootstrap.mock.invocationCallOrder[0]).toBeLessThan(services.validateAuthentication.mock.invocationCallOrder[0])
    // One query key holds each result (UIX-110).
    expect((queryClient.getQueryData(bootKeys.tenant) as TenantBootstrap).tenant.name).toBe('acme')
    expect(queryClient.getQueryData(bootKeys.session)).toEqual({ user_id: 'u-1' })
  })
})

/**
 * The gate owns the decision. Nothing downstream may render — and therefore
 * nothing may redirect — until the session verdict is in. This is what stops a
 * signed-in user glimpsing the login / no-access page on first load.
 */
describe('AppBootstrap gate (UIX-110)', () => {
  it('holds the one splash while the session is still unknown', () => {
    renderAt('/login', { status: 'unknown' })
    expect(screen.getByRole('status')).toBeInTheDocument()
    expect(screen.queryByTestId('route-tree')).not.toBeInTheDocument()
  })

  it('renders the route tree once the verdict is in', async () => {
    renderAt('/login', { status: 'anonymous' })
    expect(await screen.findByTestId('route-tree')).toBeInTheDocument()
  })

  it('an account page with an undetermined session offers a retry instead of rendering without an account', async () => {
    renderAt('/account/profile', { status: 'error' })
    expect(await screen.findByRole('heading', { name: /service unavailable/i })).toBeInTheDocument()
    expect(screen.queryByTestId('route-tree')).not.toBeInTheDocument()
  })

  it('a sign-in page still renders with an undetermined session', async () => {
    renderAt('/login', { status: 'error' })
    expect(await screen.findByTestId('route-tree')).toBeInTheDocument()
  })

  it('a failed tenant lookup is an outage, except where an explicit client can carry the flow', async () => {
    renderAt('/account/profile', { tenantError: 'down' })
    expect(await screen.findByRole('heading', { name: /service unavailable/i })).toBeInTheDocument()
  })

  it('a sign-in page renders without a tenant, from its route handle', async () => {
    renderAt('/login?client_id=app', { tenantError: 'down', status: 'anonymous' })
    expect(await screen.findByTestId('route-tree')).toBeInTheDocument()
  })

  it('a later client_id re-resolves the tenant in place, without the splash', async () => {
    const { router } = renderAt('/login', { status: 'anonymous' })
    expect(await screen.findByTestId('route-tree')).toBeInTheDocument()
    expect(services.fetchTenantBootstrap).toHaveBeenLastCalledWith(window.location.host, undefined)

    await act(() => router.navigate('/login?client_id=shop'))

    await waitFor(() => expect(services.fetchTenantBootstrap).toHaveBeenLastCalledWith(window.location.host, 'shop'))
    expect(screen.getByTestId('route-tree')).toBeInTheDocument()
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
  })

  it('a step without a client_id keeps the theme of the app being signed in to; account pages do not (PLT-058)', async () => {
    const { router } = renderAt('/login?client_id=shop', { status: 'anonymous' })
    expect(await screen.findByTestId('route-tree')).toBeInTheDocument()

    await act(() => router.navigate('/oauth/consent/abc'))
    expect(services.fetchTenantBootstrap).toHaveBeenCalledTimes(1)
    expect(services.fetchTenantBootstrap).toHaveBeenLastCalledWith(window.location.host, 'shop')

    await act(() => router.navigate('/account/profile'))
    await waitFor(() => expect(services.fetchTenantBootstrap).toHaveBeenLastCalledWith(window.location.host, undefined))
  })
})
