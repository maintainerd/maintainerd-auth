import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { Provider } from 'react-redux'
import { configureStore } from '@reduxjs/toolkit'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { authReducer } from '@/store/auth/reducers'
import { tenantReducer } from '@/store/tenant/reducers'
import type { AuthStatus } from '@/store/auth/types'
import type { TenantEntity } from '@/services/api/tenants/types'
import { AppBootstrap } from './AppBootstrap'

// The boot requests themselves are covered in app/boot.test.ts.
const bootAsyncMock = vi.hoisted(() => vi.fn(() => () => Promise.resolve()))
vi.mock('@/app/boot', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/app/boot')>()),
  bootAsync: bootAsyncMock,
}))

// The language preference read by useLocaleSync.
vi.mock('@/services/api/account', () => ({ fetchUserSettings: vi.fn().mockResolvedValue({}) }))

vi.mock('./RouteGuard', () => ({
  RouteGuard: ({ children }: { children: React.ReactNode }) => children,
}))

const tenant = {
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
} as TenantEntity

function renderAt(route: string, { status = 'authenticated', tenantError = null }: { status?: AuthStatus; tenantError?: string | null } = {}) {
  const base = configureStore({ reducer: { auth: authReducer, tenant: tenantReducer } }).getState()
  const store = configureStore({
    reducer: { auth: authReducer, tenant: tenantReducer },
    preloadedState: {
      auth: { ...base.auth, status, isAuthenticated: status === 'authenticated' },
      tenant: { ...base.tenant, currentTenant: tenantError ? null : tenant, error: tenantError },
    },
  })
  return render(
    <Provider store={store}>
      <QueryClientProvider client={createTestQueryClient()}>
        <MemoryRouter initialEntries={[route]}>
          <AppBootstrap>
            <div data-testid="route-tree">routes</div>
          </AppBootstrap>
        </MemoryRouter>
      </QueryClientProvider>
    </Provider>,
  )
}

afterEach(() => {
  bootAsyncMock.mockClear()
  document.documentElement.removeAttribute('style')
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

  it('boots once, passing the URL client_id', async () => {
    renderAt('/oauth/authorize?client_id=client-abc')

    expect(await screen.findByTestId('route-tree')).toBeInTheDocument()
    expect(bootAsyncMock).toHaveBeenCalledTimes(1)
    expect(bootAsyncMock).toHaveBeenCalledWith('client-abc')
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

  it('renders the route tree once the verdict is in', () => {
    renderAt('/login', { status: 'anonymous' })
    expect(screen.getByTestId('route-tree')).toBeInTheDocument()
  })

  it('an account page with an undetermined session offers a retry instead of rendering without an account', () => {
    renderAt('/account/profile', { status: 'error' })
    expect(screen.getByRole('heading', { name: /service unavailable/i })).toBeInTheDocument()
    expect(screen.queryByTestId('route-tree')).not.toBeInTheDocument()
  })

  it('a sign-in page still renders with an undetermined session', () => {
    renderAt('/login', { status: 'error' })
    expect(screen.getByTestId('route-tree')).toBeInTheDocument()
  })

  it('a failed tenant lookup is an outage, except where an explicit client can carry the flow', () => {
    renderAt('/account/profile', { tenantError: 'down' })
    expect(screen.getByRole('heading', { name: /service unavailable/i })).toBeInTheDocument()
  })
})
