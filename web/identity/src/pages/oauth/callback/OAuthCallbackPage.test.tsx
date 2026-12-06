/**
 * TST-022 cases 1, 4 and 5 on the identity app's own federated-login callback:
 * a provider error, a forged state and a replayed callback URL never reach the
 * token endpoint; a valid one exchanges exactly once.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { PENDING_FLOW_MAX_AGE_MS, savePendingOAuthFlow, type PendingOAuthFlow } from '@/utils/oauthFlow'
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
const pending = (state: string, extra: Partial<PendingOAuthFlow> = {}) =>
  savePendingOAuthFlow({ state, codeVerifier: 'verifier', clientId: 'surface', redirectUri: 'https://id.test/callback', idpHint: 'idp', ...extra })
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

  // Case 2: a flow older than the server's authorize-request lifetime is stale.
  it('a callback for a flow older than the limit never calls /token', async () => {
    vi.useFakeTimers({ now: new Date('2026-12-06T10:00:00Z'), toFake: ['Date'] })
    try {
      pending('s1')
      vi.setSystemTime(Date.now() + PENDING_FLOW_MAX_AGE_MS + 1)
      open('code=c1&state=s1')
      expect(await screen.findByText(/expired or was already used/i)).toBeInTheDocument()
      expect(exchange).not.toHaveBeenCalled()
      expect(sessionStorage.getItem(PENDING_KEY)).toBeNull()
    } finally {
      vi.useRealTimers()
    }
  })

  // Case 4: "Back to sign in" after a provider error resumes the flow's own
  // continuation, and only one that passes the success path's guards.
  describe('return_to on the error path', () => {
    const backToSignIn = async () => userEvent.click(await screen.findByRole('button', { name: /back to sign in/i }))

    it.each([
      ['an account re-authentication', { returnTo: '/account/delete' }, '/login?return_to=%2Faccount%2Fdelete'],
      ['a downstream authorize request', { continueTo: '/oauth/authorize?client_id=console' }, `/login?${new URLSearchParams({ return_to: '/oauth/authorize?client_id=console' })}`],
    ])('keeps %s', async (_name, extra, expected) => {
      pending('s1', extra)
      open('error=access_denied&state=s1')
      await backToSignIn()
      expect(navigateMock).toHaveBeenCalledWith(expected, { replace: true })
    })

    it.each([
      ['an off-origin returnTo', { returnTo: 'https://evil.test/account/delete' }],
      ['a scheme-relative returnTo', { returnTo: '//evil.test/account/delete' }],
      ['a returnTo outside the allowlist', { returnTo: '/account/profile' }],
      ['a continuation that restarts a broker leg', { continueTo: '/oauth/authorize?client_id=console&idp_hint=x' }],
      ['an off-origin continuation', { continueTo: 'https://evil.test/oauth/authorize' }],
    ])('drops %s', async (_name, extra) => {
      pending('s1', extra)
      open('error=access_denied&state=s1')
      await backToSignIn()
      expect(navigateMock).toHaveBeenCalledWith({ pathname: '/login' }, { replace: true })
    })

    it('ignores the stored flow when the error carries another state', async () => {
      pending('s1', { returnTo: '/account/delete' })
      open('error=access_denied&state=forged')
      await backToSignIn()
      expect(navigateMock).toHaveBeenCalledWith({ pathname: '/login' }, { replace: true })
      expect(sessionStorage.getItem(PENDING_KEY)).toBeNull()
    })

    it('keeps it when the token exchange itself fails', async () => {
      exchange.mockRejectedValue(new Error('invalid_grant'))
      pending('s1', { returnTo: '/account/delete' })
      open('code=c1&state=s1')
      await backToSignIn()
      expect(navigateMock).toHaveBeenCalledWith('/login?return_to=%2Faccount%2Fdelete', { replace: true })
    })
  })
})
