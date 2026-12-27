/**
 * UIX-101: the forced password change must render on /login with the real
 * session query and RouteGuard (the reducer used to mark the user signed in with no account,
 * and the guard redirected away), then sign in without a second MFA prompt.
 */
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import { createMemoryRouter, Outlet, RouterProvider, useLocation } from 'react-router-dom'
import { authStatusOf, bootKeys } from '@/app/boot'
import { RouteGuard } from '@/components/auth/RouteGuard'
import { createTestQueryClient } from '@/test/utils'
import LoginForm from './LoginForm'

const { loginMock, verifyMFALoginMock, completeMock, validateAuthenticationMock } = vi.hoisted(() => ({
  loginMock: vi.fn(),
  verifyMFALoginMock: vi.fn(),
  completeMock: vi.fn(),
  validateAuthenticationMock: vi.fn(),
}))

vi.mock('@/services/api/auth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/auth')>('@/services/api/auth')
  return {
    ...actual,
    login: loginMock,
    verifyMFALogin: verifyMFALoginMock,
    completePasswordChangeLogin: completeMock,
    validateAuthentication: validateAuthenticationMock,
  }
})

const account = {
  user_id: 'u1',
  email: 'user@example.com',
  phone: '',
  email_verified: true,
  phone_verified: false,
  profiles: [{ profile_id: 'p1', first_name: 'Test', display_name: 'Test', default: true }],
  roles: [],
  permissions: [],
}
const ticket = { client_id: 'c1', token: 't', expires: '1', sig: 's', amr: 'pwd,otp' }

function Where() {
  const location = useLocation()
  return <div data-testid="where">{location.pathname + location.search}</div>
}

// The session verdict as the guard reads it.
const sessionStatus = (queryClient: QueryClient) => authStatusOf(queryClient.getQueryState(bootKeys.session) as never)

function renderLogin(route: string) {
  const queryClient = createTestQueryClient({ account: null })
  const router = createMemoryRouter(
    [{
      element: <RouteGuard><Outlet /></RouteGuard>,
      children: [
        { path: '/login', element: <LoginForm />, handle: { access: 'guest' } },
        { path: '/login-success', element: <Where />, handle: { access: 'continuation' } },
        { path: '*', element: <Where /> },
      ],
    }],
    { initialEntries: [route] },
  )
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return queryClient
}

async function signIn() {
  const user = userEvent.setup()
  await user.type(screen.getByRole('textbox', { name: /email/i }), 'user@example.com')
  await user.type(screen.getByLabelText(/^password/i), 'Old-password1!')
  await user.click(screen.getByRole('button', { name: 'Sign in' }))
  return user
}

async function setNewPassword(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText(/^new password/i), 'N3w-Passw0rd!x')
  await user.type(screen.getByLabelText(/^confirm password/i), 'N3w-Passw0rd!x')
  await user.click(screen.getByRole('button', { name: 'Set new password' }))
}

describe('LoginForm forced password change (UIX-101)', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
  })

  it('shows the change step on /login and stays anonymous', async () => {
    loginMock.mockResolvedValue({ success: true, data: { require_password_change: true, password_change_params: ticket } })
    const queryClient = renderLogin('/login?request_id=req-1')

    await signIn()

    expect(await screen.findByRole('heading', { name: 'Set a new password' })).toBeInTheDocument()
    // UIX-112: the step change moves focus to the new heading.
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Set a new password' })).toHaveFocus())
    expect(screen.queryByTestId('where')).not.toBeInTheDocument()
    expect(sessionStatus(queryClient)).toBe('anonymous')
    expect(validateAuthenticationMock).not.toHaveBeenCalled()
  })

  it('after MFA: changes the password and continues with request_id, no second MFA', async () => {
    loginMock.mockResolvedValue({
      success: true,
      data: { mfa_required: true, mfa_challenge_token: 'ch', mfa_allowed_methods: ['totp'], mfa_totp_digits: 6 },
    })
    verifyMFALoginMock.mockResolvedValue({ success: true, data: { require_password_change: true, password_change_params: ticket } })
    completeMock.mockResolvedValue({ success: true, data: {} })
    validateAuthenticationMock.mockResolvedValue(account)
    const queryClient = renderLogin('/login?request_id=req-1')

    const user = await signIn()
    await user.type(await screen.findByLabelText(/code/i), '123456')
    await user.click(screen.getByRole('button', { name: /verify/i }))

    expect(await screen.findByRole('heading', { name: 'Set a new password' })).toBeInTheDocument()
    expect(sessionStatus(queryClient)).toBe('anonymous')

    await setNewPassword(user)

    await waitFor(() => expect(screen.getByTestId('where')).toHaveTextContent('/login-success?request_id=req-1'))
    expect(completeMock).toHaveBeenCalledWith({ new_password: 'N3w-Passw0rd!x' }, ticket)
    expect(loginMock).toHaveBeenCalledTimes(1)
    expect(verifyMFALoginMock).toHaveBeenCalledTimes(1)
    expect(sessionStatus(queryClient)).toBe('authenticated')
  })
})
