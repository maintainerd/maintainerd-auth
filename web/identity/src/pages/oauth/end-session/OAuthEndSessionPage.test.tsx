/**
 * UIX-118: RP-initiated logout. With an id_token_hint it signs out at once;
 * without one the user confirms first (RP-Initiated Logout 1.0 §2); with no
 * session there is nothing to confirm.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { API_CONFIG } from '@/services/api/config'
import OAuthEndSessionPage from './OAuthEndSessionPage'

vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))
const auth = vi.hoisted(() => ({ isAuthenticated: true }))
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => auth }))

const { clientNameMock } = vi.hoisted(() => ({ clientNameMock: vi.fn() }))
vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return { ...actual, fetchClientName: clientNameMock }
})

const originalLocation = window.location
let assignMock: ReturnType<typeof vi.fn>

function at(search: string) {
  assignMock = vi.fn()
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { origin: originalLocation.origin, pathname: '/oauth/end_session', search, assign: assignMock },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  auth.isAuthenticated = true
})
afterEach(() => Object.defineProperty(window, 'location', { configurable: true, value: originalLocation }))

describe('OAuthEndSessionPage', () => {
  it('signs out straight away with an id_token_hint', () => {
    at('?id_token_hint=h&post_logout_redirect_uri=https%3A%2F%2Fapp.example%2Fbye')
    renderWithProviders(<OAuthEndSessionPage />, { route: '/oauth/end_session', path: '/oauth/end_session' })
    expect(assignMock).toHaveBeenCalledWith(expect.stringContaining('/oauth/end_session?id_token_hint=h'))
  })

  it('asks first without a hint, and signs out only on confirmation', async () => {
    clientNameMock.mockResolvedValue('Storefront')
    const user = userEvent.setup()
    at('?client_id=app')
    renderWithProviders(<OAuthEndSessionPage />, { route: '/oauth/end_session', path: '/oauth/end_session' })

    expect(screen.getByRole('heading', { name: 'Sign out?' })).toBeInTheDocument()
    // UIX-105: the confirmation names the application that asked.
    expect(await screen.findByText('Storefront asked to sign you out of your account.')).toBeInTheDocument()
    expect(clientNameMock).toHaveBeenCalledWith('app')
    expect(assignMock).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Sign out' }))
    expect(assignMock).toHaveBeenCalledWith(expect.stringContaining('/oauth/end_session?client_id=app'))
  })

  it('goes straight to the server when there is no session to confirm ending', () => {
    auth.isAuthenticated = false
    at('?client_id=console&post_logout_redirect_uri=https%3A%2F%2Fconsole.example%2Flogout')
    renderWithProviders(<OAuthEndSessionPage />, { route: '/oauth/end_session', path: '/oauth/end_session' })
    expect(screen.queryByRole('heading', { name: 'Sign out?' })).not.toBeInTheDocument()
    expect(assignMock).toHaveBeenCalledWith(expect.stringContaining('/oauth/end_session?client_id=console&post_logout_redirect_uri='))
  })

  it('keeps the generic copy when the client cannot be named', async () => {
    at('')
    renderWithProviders(<OAuthEndSessionPage />, { route: '/oauth/end_session', path: '/oauth/end_session' })
    expect(screen.getByText('An application asked to sign you out of your account.')).toBeInTheDocument()
    expect(clientNameMock).not.toHaveBeenCalled()
  })

  // TST-022 case 9: the page never follows post_logout_redirect_uri itself. Every
  // path hands the request to the server's end_session endpoint, which redirects
  // only to a URI registered for the client.
  describe('post_logout_redirect_uri comes only from the server', () => {
    const hostile = 'https://evil.example/phish'
    const endSessionEndpoint = new URL(`${API_CONFIG.BASE_URL}/oauth/end_session`, originalLocation.origin)
    const assignedTo = () => {
      expect(assignMock).toHaveBeenCalledTimes(1)
      return new URL(assignMock.mock.calls[0][0] as string, originalLocation.origin)
    }

    it.each([
      ['with an id_token_hint', true, `?id_token_hint=h&post_logout_redirect_uri=${encodeURIComponent(hostile)}`],
      ['with no session', false, `?client_id=app&post_logout_redirect_uri=${encodeURIComponent(hostile)}`],
      ['with a script URI', true, `?id_token_hint=h&post_logout_redirect_uri=${encodeURIComponent('javascript:alert(1)')}`],
    ])('%s the browser goes to the end_session endpoint, the URI only as a parameter', (_name, signedIn, search) => {
      auth.isAuthenticated = signedIn
      at(search)
      renderWithProviders(<OAuthEndSessionPage />, { route: '/oauth/end_session', path: '/oauth/end_session' })
      const target = assignedTo()
      expect(`${target.origin}${target.pathname}`).toBe(`${endSessionEndpoint.origin}${endSessionEndpoint.pathname}`)
      expect(target.searchParams.get('post_logout_redirect_uri')).toBe(new URLSearchParams(search).get('post_logout_redirect_uri'))
    })

    it('after confirmation too, and "stay signed in" never leaves the app', async () => {
      const user = userEvent.setup()
      at(`?client_id=app&post_logout_redirect_uri=${encodeURIComponent(hostile)}`)
      const first = renderWithProviders(<OAuthEndSessionPage />, { route: '/oauth/end_session', path: '/oauth/end_session' })
      await user.click(screen.getByRole('button', { name: 'Stay signed in' }))
      expect(assignMock).not.toHaveBeenCalled()
      first.unmount()

      at(`?client_id=app&post_logout_redirect_uri=${encodeURIComponent(hostile)}`)
      renderWithProviders(<OAuthEndSessionPage />, { route: '/oauth/end_session', path: '/oauth/end_session' })
      await user.click(screen.getByRole('button', { name: 'Sign out' }))
      expect(assignedTo().pathname).toBe(endSessionEndpoint.pathname)
    })
  })
})
