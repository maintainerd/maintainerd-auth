/**
 * TST-022 cases 1, 4 and 5 on the identity app's own federated-login callback:
 * a provider error, a forged state and a replayed callback URL never reach the
 * token endpoint; a valid one exchanges exactly once.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/utils'
import { savePendingOAuthFlow } from '@/utils/oauthFlow'
import OAuthCallbackPage from './OAuthCallbackPage'

const { exchange, navigateMock, finish } = vi.hoisted(() => ({ exchange: vi.fn(), navigateMock: vi.fn(), finish: vi.fn() }))

vi.mock('react-router-dom', async () => {
  const actual = await vi.importActual<typeof import('react-router-dom')>('react-router-dom')
  return { ...actual, useNavigate: () => navigateMock }
})
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ refreshAccount: vi.fn().mockResolvedValue({}) }) }))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))
vi.mock('@/services/api/oauth', () => ({ exchangeAuthorizationCode: exchange }))
vi.mock('@/utils/oauthContinuation', () => ({ finishAuthStep: finish }))

const PENDING_KEY = 'maintainerd.auth.identity.oauth.pending'
const pending = (state: string) =>
  savePendingOAuthFlow({ state, codeVerifier: 'verifier', clientId: 'surface', redirectUri: 'https://id.test/callback', idpHint: 'idp' })
const open = (query: string) => renderWithProviders(<OAuthCallbackPage />, { route: `/callback?${query}`, path: '/callback' })

describe('OAuthCallbackPage', () => {
  beforeEach(() => {
    sessionStorage.clear()
    vi.clearAllMocks()
    exchange.mockResolvedValue(undefined)
  })

  it.each(['access_denied', 'login_required'])('error=%s never calls /token and clears the flow', async (error) => {
    pending('s1')
    open(`error=${error}&error_description=%3Cb%3Espoof%3C%2Fb%3E&state=s1`)
    expect(await screen.findByRole('alert')).toBeInTheDocument()
    expect(screen.queryByText(/spoof/)).not.toBeInTheDocument()
    expect(exchange).not.toHaveBeenCalled()
    expect(sessionStorage.getItem(PENDING_KEY)).toBeNull()
  })

  it('a forged state never calls /token', async () => {
    pending('real')
    open('code=c&state=forged')
    expect(await screen.findByText(/expired or was already used/i)).toBeInTheDocument()
    expect(exchange).not.toHaveBeenCalled()
    expect(sessionStorage.getItem(PENDING_KEY)).toBeNull()
  })

  it('exchanges a valid callback once; the same URL loaded again (back button) does not', async () => {
    pending('s1')
    const first = open('code=c1&state=s1')
    await vi.waitFor(() => expect(finish).toHaveBeenCalledTimes(1))
    expect(exchange).toHaveBeenCalledTimes(1)
    expect(exchange).toHaveBeenCalledWith({ clientId: 'surface', code: 'c1', redirectUri: 'https://id.test/callback', codeVerifier: 'verifier' })
    first.unmount()

    open('code=c1&state=s1')
    expect(await screen.findByText(/expired or was already used/i)).toBeInTheDocument()
    expect(exchange).toHaveBeenCalledTimes(1)
  })

  // UIX-115: a provider sign-in started for re-authentication keeps its return path.
  it('hands the re-auth return path through the provider round trip', async () => {
    savePendingOAuthFlow({ state: 's1', codeVerifier: 'verifier', clientId: 'surface', redirectUri: 'https://id.test/callback', idpHint: 'idp', returnTo: '/account/delete' })
    open('code=c1&state=s1')
    await vi.waitFor(() => expect(finish).toHaveBeenCalledWith(expect.objectContaining({ returnTo: '/account/delete' })))
  })
})
