/**
 * Pseudo-locale smoke test of the shell (UIX-117): with every catalog message
 * accented, any plain ASCII letter left on screen is copy that bypassed t().
 */
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import { createMemoryRouter, MemoryRouter, RouterProvider } from 'react-router-dom'
import { QueryClientProvider } from '@tanstack/react-query'
import i18n from '@/i18n'
import { createTestQueryClient } from '@/test/utils'
import { switchToPseudoLocale, untranslatedText } from '@maintainerd/auth-platform/test/pseudo'
import { en } from '@/i18n/locales/en'
import AccountLayout from '@/components/layout/AccountLayout'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { RouteErrorBoundary } from '@/components/ErrorBoundary'
import NotFoundPage from '@/pages/not-found/NotFoundPage'
import ServiceUnavailablePage from '@/pages/service-unavailable/ServiceUnavailablePage'
import TooManyRequestsPage from '@/pages/too-many-requests/TooManyRequestsPage'
import NoAccessPage from '@/pages/no-access/NoAccessPage'

// No tenant brand on screen: a company name is data, not copy.
vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({ currentTenant: { branding: { company_name: '', show_logo_label: false, identity_show_logo_label: false, metadata: {} } } }),
}))
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ logout: vi.fn(), isAuthenticated: true }) }))

function Crash(): never {
  throw new Error('boom')
}

function renderShell(ui: React.ReactNode) {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <MemoryRouter>{ui}</MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('identity shell in a pseudo-locale', () => {
  beforeAll(() => switchToPseudoLocale(en))
  afterAll(() => i18n.changeLanguage('en-US'))

  it.each([
    ['service unavailable', <ServiceUnavailablePage />],
    ['not found', <NotFoundPage />],
    ['too many requests', <TooManyRequestsPage />],
    ['no access', <NoAccessPage />],
    ['account layout', () => <AccountLayout title={i18n.t('account.security.title')}><span /></AccountLayout>],
  ])('%s has no untranslated text', (_name, ui) => {
    renderShell(typeof ui === 'function' ? ui() : ui)
    expect(untranslatedText()).toEqual([])
  })

  it('the loading splash has no untranslated text', async () => {
    renderShell(<AppLoadingScreen />)
    await screen.findByRole('status')
    await new Promise((resolve) => setTimeout(resolve, 200))
    expect(untranslatedText()).toEqual([])
  })

  it('the error page has no untranslated text', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const router = createMemoryRouter([{ path: '/', element: <Crash />, errorElement: <RouteErrorBoundary /> }])
    render(
      <QueryClientProvider client={createTestQueryClient()}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    )
    expect(untranslatedText()).toEqual([])
  })
})
