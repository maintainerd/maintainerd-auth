import { describe, it, expect, vi, beforeEach } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/utils'
import OAuthCallbackPage from './OAuthCallbackPage'

const { exchange, startLogin, navigateMock } = vi.hoisted(() => ({
  exchange: vi.fn(),
  startLogin: vi.fn(),
  navigateMock: vi.fn(),
}))

vi.mock('react-router-dom', async () => {
  const actual = await vi.importActual<typeof import('react-router-dom')>('react-router-dom')
  return { ...actual, useNavigate: () => navigateMock }
})
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ refreshAccount: vi.fn() }) }))
vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({ currentTenant: { name: 'acme' }, consoleClient: { client_id: 'cc' }, identityUrl: 'https://id.test' }),
}))
vi.mock('@/services/api/oauth', () => ({ exchangeAuthorizationCode: exchange, startConsoleOAuthLogin: startLogin }))

const PENDING_KEY = 'maintainerd.auth.console.oauth.pending'
const pending = (state: string) =>
  sessionStorage.setItem(PENDING_KEY, JSON.stringify({ state, codeVerifier: 'v', clientId: 'cc', tenantId: 'acme', returnTo: '', redirectUri: 'r' }))

describe('OAuthCallbackPage (UIX-005)', () => {
  beforeEach(() => {
    sessionStorage.clear()
    vi.clearAllMocks()
  })

  it.each([
    ['access_denied', 'Sign-in was cancelled.'],
    ['login_required', 'You need to sign in again.'],
    ['interaction_required', 'Sign-in needs your input. Try again to continue.'],
    ['consent_required', 'Sign-in needs your consent. Try again to continue.'],
    ['server_error', 'The sign-in service ran into a problem.'],
    ['temporarily_unavailable', 'The sign-in service is busy. Try again in a moment.'],
  ])('error=%s shows its message, the escaped description and clears the flow', async (error, message) => {
    pending('s1')
    renderWithProviders(<OAuthCallbackPage />, {
      route: `/auth/callback?error=${error}&error_description=%3Cb%3Enope%3C%2Fb%3E&state=s1`,
    })
    expect(await screen.findByRole('heading', { name: message })).toBeInTheDocument()
    expect(screen.getByText('<b>nope</b>')).toBeInTheDocument()
    expect(sessionStorage.getItem(PENDING_KEY)).toBeNull()
    expect(exchange).not.toHaveBeenCalled()
    expect(navigateMock).not.toHaveBeenCalledWith('/no-access', expect.anything())
  })

  it('offers a retry that starts a fresh sign-in', async () => {
    renderWithProviders(<OAuthCallbackPage />, { route: '/auth/callback?error=access_denied&state=s1' })
    ;(await screen.findByRole('button', { name: 'Try again' })).click()
    expect(startLogin).toHaveBeenCalledWith({ tenantId: 'acme', clientId: 'cc', identityUrl: 'https://id.test' })
  })

  it('a state mismatch fails and clears the stored flow', async () => {
    pending('real')
    renderWithProviders(<OAuthCallbackPage />, { route: '/auth/callback?code=c&state=forged' })
    expect(await screen.findByRole('heading', { name: /expired or was already used/i })).toBeInTheDocument()
    expect(sessionStorage.getItem(PENDING_KEY)).toBeNull()
  })

  it('a failed token exchange shows its error_description', async () => {
    pending('s1')
    exchange.mockRejectedValue(new Error('authorization code expired'))
    renderWithProviders(<OAuthCallbackPage />, { route: '/auth/callback?code=c&state=s1' })
    expect(await screen.findByText('authorization code expired')).toBeInTheDocument()
  })
})
