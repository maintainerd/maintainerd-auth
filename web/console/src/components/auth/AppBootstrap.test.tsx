import { describe, it, expect, vi } from 'vitest'
import { act, screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/utils'
import { reportTenantUnavailable } from '@/services/api/errors'
import { AppBootstrap } from './AppBootstrap'

// The boot requests themselves are covered in app/boot.test.ts.
vi.mock('@/app/boot', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/app/boot')>()),
  bootAsync: () => () => Promise.resolve(),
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

describe('AppBootstrap (UIX-011)', () => {
  it('shows only the splash while the session verdict is pending', () => {
    renderWithProviders(<AppBootstrap><div>app</div></AppBootstrap>, { route: '/dashboard' })
    expect(screen.getByRole('status')).toBeInTheDocument()
    expect(screen.queryByText('route tree')).not.toBeInTheDocument()
  })
})
