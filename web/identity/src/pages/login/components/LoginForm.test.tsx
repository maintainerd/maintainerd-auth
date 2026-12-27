import { describe, expect, it, vi, beforeEach } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import LoginForm from './LoginForm'

const { sendMagicLinkMock, fetchOAuthConnectionsMock, loginMock, navigateMock } = vi.hoisted(() => ({
  sendMagicLinkMock: vi.fn(),
  fetchOAuthConnectionsMock: vi.fn(),
  loginMock: vi.fn(),
  navigateMock: vi.fn(),
}))

vi.mock('@/services/api/auth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/auth')>('@/services/api/auth')
  return { ...actual, sendMagicLink: sendMagicLinkMock }
})

vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return { ...actual, fetchOAuthConnections: fetchOAuthConnectionsMock }
})

vi.mock('@/hooks/useAuth', () => ({
  useAuth: () => ({ login: loginMock }),
}))

vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({
    getCurrentTenant: () => ({
      identifier: 'acme',
      registration_config: { self_registration_enabled: true },
    }),
    // This suite exercises magic-link sign-in, which is opt-in per client — so
    // the surface under test has it turned on.
    bootstrap: { magic_link_enabled: true },
  }),
}))

vi.mock('@/hooks/useToast', () => ({
  useToast: () => ({ showSuccess: vi.fn() }),
}))

vi.mock('react-router-dom', async () => {
  const actual = await vi.importActual<typeof import('react-router-dom')>('react-router-dom')
  return { ...actual, useNavigate: () => navigateMock }
})

describe('LoginForm passwordless sign-in', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
  })

  it('requires an identifier without requiring a password', async () => {
    const user = userEvent.setup()
    renderWithProviders(<LoginForm />, { route: '/login?client_id=identity', path: '/login' })

    await user.click(screen.getByRole('button', { name: 'Email me a sign-in link' }))

    expect(await screen.findByText('Email or username is required')).toBeInTheDocument()
    expect(sendMagicLinkMock).not.toHaveBeenCalled()
  })

  it('shows progress and a check-email state for a client-scoped request', async () => {
    const user = userEvent.setup()
    let finishSending!: () => void
    sendMagicLinkMock.mockReturnValueOnce(new Promise<void>((resolve) => { finishSending = resolve }))
    renderWithProviders(<LoginForm />, { route: '/login?client_id=identity', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'user@example.com')
    await user.click(screen.getByRole('button', { name: 'Email me a sign-in link' }))

    expect(await screen.findByRole('button', { name: 'Sending sign-in link…' })).toBeDisabled()
    expect(sendMagicLinkMock).toHaveBeenCalledWith('user@example.com', {
      clientId: 'identity',
    })

    finishSending()
    expect(await screen.findByRole('heading', { name: 'Check your email' })).toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('button', { name: 'Back to password sign in' })).toBeEnabled())
  })

  it('shows the backend error when no account exists for the email', async () => {
    const user = userEvent.setup()
    sendMagicLinkMock.mockRejectedValueOnce(new Error('no account found with that email address'))
    renderWithProviders(<LoginForm />, { route: '/login?client_id=identity', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'missing@example.com')
    await user.click(screen.getByRole('button', { name: 'Email me a sign-in link' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('no account found with that email address')
    expect(screen.queryByRole('heading', { name: 'Check your email' })).not.toBeInTheDocument()
  })

  it('renders connected broker providers for an OAuth authorize request', async () => {
    const user = userEvent.setup()
    fetchOAuthConnectionsMock.mockResolvedValueOnce({
      password_enabled: false,
      connections: [
        {
          identifier: 'google',
          display_name: 'Google',
          provider: 'google',
          provider_type: 'oidc',
          is_default: true,
          display_order: 0,
        },
      ],
    })
    renderWithProviders(
      <LoginForm />,
      {
        route: '/login?client_id=external&response_type=code&redirect_uri=https%3A%2F%2Fapp.example%2Fcb&state=abc&return_to=%2Fauthorize%3Fclient_id%3Dexternal%26response_type%3Dcode%26redirect_uri%3Dhttps%253A%252F%252Fapp.example%252Fcb%26state%3Dabc',
        path: '/login',
      },
    )

    await user.click(await screen.findByRole('button', { name: 'Continue with Google' }))

    expect(fetchOAuthConnectionsMock).toHaveBeenCalledWith('external')
    expect(navigateMock).toHaveBeenCalledWith(
      '/authorize?client_id=external&response_type=code&redirect_uri=https%3A%2F%2Fapp.example%2Fcb&state=abc&idp_hint=google',
      { replace: true },
    )
  })

  it('does not treat raw OAuth params on /login as an OAuth continuation', () => {
    renderWithProviders(
      <LoginForm />,
      {
        route: '/login?client_id=external&response_type=code&redirect_uri=https%3A%2F%2Fapp.example%2Fcb&state=abc',
        path: '/login',
      },
    )

    expect(fetchOAuthConnectionsMock).not.toHaveBeenCalled()
    expect(screen.queryByRole('button', { name: /Continue with/i })).not.toBeInTheDocument()
  })

  it('does not resume a stale OAuth return after direct login', async () => {
    const user = userEvent.setup()
    sessionStorage.setItem('maintainerd_auth_oauth_return_to', '/authorize?client_id=old-client&response_type=code')
    loginMock.mockResolvedValueOnce({
      mfaRequired: false,
      account: {
        user_id: 'user-1',
        email: 'user@example.com',
        phone: '',
        email_verified: true,
        phone_verified: false,
        profiles: [{ profile_id: 'profile-1', first_name: 'Test', display_name: 'Test', default: true }],
        roles: [],
        permissions: [],
        tenant: { tenant_id: 'tenant-1', name: 'acme', display_name: 'Acme' },
      },
    })
    renderWithProviders(<LoginForm />, { route: '/login', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'user@example.com')
    await user.type(screen.getByLabelText(/password/i), 'Password123!')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith('/login-success', { replace: true }))
    expect(navigateMock).not.toHaveBeenCalledWith(expect.stringContaining('/authorize'), expect.anything())
    expect(sessionStorage.getItem('maintainerd_auth_oauth_return_to')).toBeNull()
  })

  // UIX-115: a re-authentication asked for by an account page lands back on it.
  it('returns to the account page that asked for a fresh sign-in', async () => {
    const user = userEvent.setup()
    loginMock.mockResolvedValueOnce({
      mfaRequired: false,
      account: {
        user_id: 'user-1',
        email: 'user@example.com',
        email_verified: true,
        profiles: [{ profile_id: 'profile-1', first_name: 'Test', display_name: 'Test', default: true }],
      },
    })
    renderWithProviders(<LoginForm />, { route: '/login?return_to=%2Faccount%2Fdelete', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'user@example.com')
    await user.type(screen.getByLabelText(/password/i), 'Password123!')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith('/account/delete', { replace: true }))
    expect(navigateMock).not.toHaveBeenCalledWith('/login-success', expect.anything())
  })

  // UIX-103: OIDC login_hint pre-fills the identifier.
  it('pre-fills the identifier from login_hint', () => {
    renderWithProviders(<LoginForm />, { route: '/login?login_hint=alice%40example.com', path: '/login' })
    expect(screen.getByRole('textbox', { name: /email/i })).toHaveValue('alice@example.com')
  })

  // UIX-104: routing follows the typed code, not the backend sentence.
  it('words a wrong email or password for the person, not in the API terms (UIX-334)', async () => {
    const user = userEvent.setup()
    loginMock.mockRejectedValueOnce({ message: 'Invalid credentials', code: 'invalid_credentials' })
    renderWithProviders(<LoginForm />, { route: '/login', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'user@example.com')
    await user.type(screen.getByLabelText(/password/i), 'Password123!')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('The email, username or password is incorrect.')
  })

  it('routes email_not_verified by code whatever the wording', async () => {
    const user = userEvent.setup()
    loginMock.mockRejectedValueOnce({ message: 'Please confirm your address first', code: 'email_not_verified' })
    renderWithProviders(<LoginForm />, { route: '/login', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'user@example.com')
    await user.type(screen.getByLabelText(/password/i), 'Password123!')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith({ pathname: '/email-verification', search: '' }, { replace: true, state: { sendCode: true } }))
    // UIX-246: the address is handed to the verification step.
    expect(sessionStorage.getItem('register_email')).toBe('user@example.com')
  })

  it('does not hand a username to the verification step as an address', async () => {
    const user = userEvent.setup()
    loginMock.mockRejectedValueOnce({ message: 'email is not verified', code: 'email_not_verified' })
    renderWithProviders(<LoginForm />, { route: '/login', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'ada.l')
    await user.type(screen.getByLabelText(/password/i), 'Password123!')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith({ pathname: '/email-verification', search: '' }, { replace: true, state: { sendCode: true } }))
    expect(sessionStorage.getItem('register_email')).toBeNull()
  })

  // UIX-247: the sign-in password has the server's 128-character limit.
  it('refuses a password over 128 characters with the limit in the text', async () => {
    const user = userEvent.setup()
    renderWithProviders(<LoginForm />, { route: '/login', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'user@example.com')
    await user.click(screen.getByLabelText(/password/i))
    await user.paste('a'.repeat(129))
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    expect(await screen.findByText('Password must not exceed 128 characters')).toBeInTheDocument()
    expect(loginMock).not.toHaveBeenCalled()
  })

  // UIX-247: a 400 shows the server's reason, not the bare "Validation failed".
  it('shows the first server validation detail instead of "Validation failed"', async () => {
    const user = userEvent.setup()
    loginMock.mockRejectedValueOnce({
      message: 'Validation failed',
      status: 400,
      responseData: { error: 'Validation failed', details: { password: 'Password must not exceed 128 characters' } },
    })
    renderWithProviders(<LoginForm />, { route: '/login', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'user@example.com')
    await user.type(screen.getByLabelText(/password/i), 'Password123!')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Password must not exceed 128 characters')
  })

  // UIX-107: a lockout stays on the form with the ways out and a countdown.
  it('shows a lockout inline with recovery links and a countdown', async () => {
    const user = userEvent.setup()
    loginMock.mockRejectedValueOnce({ message: 'account is temporarily locked', code: 'account_locked', retryAfter: 30 })
    renderWithProviders(<LoginForm />, { route: '/login?request_id=req-1', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'user@example.com')
    await user.type(screen.getByLabelText(/password/i), 'Password123!')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('account is temporarily locked')
    expect(screen.getByRole('link', { name: 'use a backup code' })).toHaveAttribute('href', '/recovery?request_id=req-1')
    expect(screen.getByRole('timer')).toHaveTextContent('30 seconds')
    // Another account may sign in, or the lock was lifted (UIX-355).
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeEnabled()
    expect(navigateMock).not.toHaveBeenCalled()
  })

  // UIX-108: free text from the URL is never rendered in the branded card.
  it('does not render error_description from the URL', () => {
    renderWithProviders(<LoginForm />, { route: '/login?error=access_denied&error_description=Call%20+1-555%20for%20support', path: '/login' })
    expect(screen.getByRole('alert')).toHaveTextContent('Access was denied.')
    expect(screen.queryByText(/555/)).not.toBeInTheDocument()
  })

  // UIX-114: the federated MFA challenge leaves the address bar once read.
  it('strips the MFA challenge from the URL and keeps the step', async () => {
    renderWithProviders(<LoginForm />, { route: '/login?mfa_challenge=secret-handle&mfa_methods=totp&client_id=app', path: '/login' })

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith({ pathname: '/login', search: 'client_id=app' }, { replace: true }))
    expect(screen.getByLabelText(/code/i)).toBeInTheDocument()
  })
})
