/**
 * UIX-118 accessibility gate: every sign-in and protocol page renders with no
 * serious or critical axe violations. Runs in CI (`npm run test:a11y`) as well
 * as in the full suite. Colour contrast is covered by the design-system
 * contrast tests (jsdom cannot compute it).
 */
import type { ReactElement } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import { Provider } from 'react-redux'
import { configureStore } from '@reduxjs/toolkit'
import { QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { authReducer } from '@/store/auth/reducers'
import { tenantReducer } from '@/store/tenant/reducers'
import { initializeAuthAsync } from '@/store/auth/actions'
import { createTestQueryClient } from '@/test/utils'
import { seriousA11yViolations } from './axe'
import LoginPage from '@/pages/login/LoginPage'
import ForgotPasswordPage from '@/pages/forgot-password/ForgotPasswordPage'
import SMSLoginPage from '@/pages/sms-login/SMSLoginPage'
import BackupCodeRecoveryPage from '@/pages/recovery/BackupCodeRecoveryPage'
import OAuthDevicePage from '@/pages/oauth/device/OAuthDevicePage'
import OAuthCIBAPage from '@/pages/oauth/ciba/OAuthCIBAPage'
import OAuthConsentPage from '@/pages/oauth/consent/OAuthConsentPage'
import LogoutPage from '@/pages/logout/LogoutPage'
import TenantUnavailablePage from '@/pages/tenant-unavailable/TenantUnavailablePage'
import { LoginMFAStep } from '@/pages/login/components/LoginMFAStep'

vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return {
    ...actual,
    lookupOAuthCIBA: vi.fn().mockResolvedValue({ client_name: 'Shop', client_id: 'shop', scopes: ['openid', 'email'], binding_message: 'Pay 42 EUR', expires_at: 0 }),
    fetchOAuthConsentChallenge: vi.fn().mockResolvedValue({
      challenge_id: 'c1', client_name: 'Photo Printer', client_id: 'printer', scopes: ['openid', 'offline_access'],
      redirect_uri: 'https://print.example.com/cb', expires_at: 0,
    }),
  }
})

function renderPage(ui: ReactElement, route: string, path: string) {
  const store = configureStore({ reducer: { auth: authReducer, tenant: tenantReducer } })
  store.dispatch(initializeAuthAsync.fulfilled(null, '', undefined))
  return render(
    <Provider store={store}>
      <QueryClientProvider client={createTestQueryClient()}>
        <MemoryRouter initialEntries={[route]}>
          <Routes>
            <Route path={path} element={ui} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </Provider>,
  )
}

const pages: [string, ReactElement, string, string, string][] = [
  ['login', <LoginPage />, '/login', '/login', 'heading'],
  ['forgot password', <ForgotPasswordPage />, '/forgot-password', '/forgot-password', 'heading'],
  ['SMS sign-in', <SMSLoginPage />, '/sms-login', '/sms-login', 'heading'],
  ['backup-code recovery', <BackupCodeRecoveryPage />, '/recovery?client_id=app', '/recovery', 'heading'],
  ['device approval', <OAuthDevicePage />, '/device', '/device', 'heading'],
  ['CIBA approval', <OAuthCIBAPage />, '/ciba?auth_req_id=r1', '/ciba', 'list'],
  ['consent', <OAuthConsentPage />, '/oauth/consent/c1', '/oauth/consent/:challengeId', 'list'],
  ['signed out', <LogoutPage />, '/logout', '/logout', 'heading'],
  ['tenant unavailable', <TenantUnavailablePage />, '/tenant-unavailable', '/tenant-unavailable', 'heading'],
  [
    'MFA step',
    <LoginMFAStep challengeToken="ch" allowedMethods={['totp', 'sms']} onVerified={() => {}} onCancel={() => {}} />,
    '/login', '/login', 'radiogroup',
  ],
]

describe('accessibility gate (axe)', () => {
  it.each(pages)('%s has no serious or critical violations', async (_name, ui, route, path, ready) => {
    const { container } = renderPage(ui, route, path)
    // Wait for the page's real content, not a loading state.
    expect((await screen.findAllByRole(ready)).length).toBeGreaterThan(0)
    expect(await seriousA11yViolations(container)).toEqual([])
  })

  // The gate must be able to fail: an unnamed button and an unlabeled input.
  it('reports a real violation', async () => {
    const { container } = render(<form><input type="text" /><button type="submit"><svg /></button></form>)
    expect((await seriousA11yViolations(container)).length).toBeGreaterThan(0)
  })
})
