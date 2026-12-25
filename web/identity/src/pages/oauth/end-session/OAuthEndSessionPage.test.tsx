/**
 * UIX-118: RP-initiated logout. With an id_token_hint it signs out at once;
 * without one the user confirms first (RP-Initiated Logout 1.0 §2); with no
 * session there is nothing to confirm. UIX-252: a failing server ends on the
 * /logout page, never on its JSON.
 */
import { StrictMode } from 'react'
import { useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { API_CONFIG } from '@/services/api/config'
import OAuthEndSessionPage from './OAuthEndSessionPage'

vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))
const auth = vi.hoisted(() => ({ isAuthenticated: true }))
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => auth }))

const { clientNameMock, endSessionMock } = vi.hoisted(() => ({ clientNameMock: vi.fn(), endSessionMock: vi.fn() }))
vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return { ...actual, fetchClientName: clientNameMock, endOAuthSession: endSessionMock }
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
  endSessionMock.mockResolvedValue({ redirect_uri: 'https://app.example/bye' })
})
afterEach(() => Object.defineProperty(window, 'location', { configurable: true, value: originalLocation }))

/** The page on every route but /logout, which prints where the app navigated. */
function App() {
  const { pathname, search } = useLocation()
  return pathname === '/logout' ? <output>{pathname + search}</output> : <OAuthEndSessionPage />
}
const show = () => renderWithProviders(<StrictMode><App /></StrictMode>, { route: '/oauth/end_session', path: '/*' })

describe('OAuthEndSessionPage', () => {
  it('signs out straight away, once, with an id_token_hint and goes where the server says', async () => {
    at('?id_token_hint=h&post_logout_redirect_uri=https%3A%2F%2Fapp.example%2Fbye')
    show()
    await waitFor(() => expect(assignMock).toHaveBeenCalledWith('https://app.example/bye'))
    expect(endSessionMock).toHaveBeenCalledExactlyOnceWith('?id_token_hint=h&post_logout_redirect_uri=https%3A%2F%2Fapp.example%2Fbye')
    expect(assignMock).toHaveBeenCalledTimes(1)
  })

  it('asks first without a hint, and signs out only on confirmation', async () => {
    clientNameMock.mockResolvedValue('Storefront')
    const user = userEvent.setup()
    at('?client_id=app')
    show()

    expect(screen.getByRole('heading', { name: 'Sign out?' })).toBeInTheDocument()
    // UIX-105: the confirmation names the application that asked.
    expect(await screen.findByText('Storefront asked to sign you out of your account.')).toBeInTheDocument()
    expect(clientNameMock).toHaveBeenCalledWith('app')
    expect(endSessionMock).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Sign out' }))
    expect(endSessionMock).toHaveBeenCalledExactlyOnceWith('?client_id=app')
    await waitFor(() => expect(assignMock).toHaveBeenCalledWith('https://app.example/bye'))
  })

  it('goes straight to the server when there is no session to confirm ending', async () => {
    auth.isAuthenticated = false
    at('?client_id=console&post_logout_redirect_uri=https%3A%2F%2Fconsole.example%2Flogout')
    show()
    expect(screen.queryByRole('heading', { name: 'Sign out?' })).not.toBeInTheDocument()
    await waitFor(() =>
      expect(endSessionMock).toHaveBeenCalledExactlyOnceWith('?client_id=console&post_logout_redirect_uri=https%3A%2F%2Fconsole.example%2Flogout'),
    )
  })

  it('keeps the generic copy when the client cannot be named', () => {
    at('')
    show()
    expect(screen.getByText('An application asked to sign you out of your account.')).toBeInTheDocument()
    expect(clientNameMock).not.toHaveBeenCalled()
  })

  // UIX-252: a 5xx or a proxy error used to be the document on screen.
  it('ends on the /logout page, the client kept, when the server fails', async () => {
    endSessionMock.mockRejectedValue(new Error('Internal server error'))
    at('?id_token_hint=h&client_id=app&post_logout_redirect_uri=https%3A%2F%2Fapp.example%2Fbye')
    show()
    expect(await screen.findByText('/logout?error=server_error&client_id=app')).toBeInTheDocument()
    expect(assignMock).not.toHaveBeenCalled()
  })

  it('opens the endpoint itself when the server has a front-channel logout page to render', async () => {
    endSessionMock.mockResolvedValue({})
    at('?id_token_hint=h')
    show()
    await waitFor(() => expect(assignMock).toHaveBeenCalledWith(`${API_CONFIG.BASE_URL}/oauth/end_session?id_token_hint=h`))
  })

  // TST-022 case 9: the page never follows post_logout_redirect_uri itself. Every
  // path hands the request to the server's end_session endpoint and goes only
  // where its answer says, which is a URI registered for the client or /logout.
  describe('post_logout_redirect_uri comes only from the server', () => {
    const hostile = 'https://evil.example/phish'
    const refused = 'https://identity.example/logout?error=invalid_request'

    it.each([
      ['with an id_token_hint', true, `?id_token_hint=h&post_logout_redirect_uri=${encodeURIComponent(hostile)}`],
      ['with no session', false, `?client_id=app&post_logout_redirect_uri=${encodeURIComponent(hostile)}`],
      ['with a script URI', true, `?id_token_hint=h&post_logout_redirect_uri=${encodeURIComponent('javascript:alert(1)')}`],
    ])('%s the URI is only a parameter of the request', async (_name, signedIn, search) => {
      auth.isAuthenticated = signedIn
      endSessionMock.mockResolvedValue({ redirect_uri: refused })
      at(search)
      show()
      await waitFor(() => expect(assignMock).toHaveBeenCalledExactlyOnceWith(refused))
      expect(endSessionMock).toHaveBeenCalledExactlyOnceWith(search)
    })

    it('after confirmation too, and "stay signed in" never leaves the app', async () => {
      const user = userEvent.setup()
      endSessionMock.mockResolvedValue({ redirect_uri: refused })
      at(`?client_id=app&post_logout_redirect_uri=${encodeURIComponent(hostile)}`)
      const first = show()
      await user.click(screen.getByRole('button', { name: 'Stay signed in' }))
      expect(endSessionMock).not.toHaveBeenCalled()
      expect(assignMock).not.toHaveBeenCalled()
      first.unmount()

      at(`?client_id=app&post_logout_redirect_uri=${encodeURIComponent(hostile)}`)
      show()
      await user.click(screen.getByRole('button', { name: 'Sign out' }))
      await waitFor(() => expect(assignMock).toHaveBeenCalledExactlyOnceWith(refused))
    })
  })
})
