/**
 * UIX-101: the forced password change must render on /login with the real store
 * and RouteGuard (the reducer used to mark the user signed in with no account,
 * and the guard redirected away), then sign in without a second MFA prompt.
 */
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Provider } from 'react-redux'
import { configureStore } from '@reduxjs/toolkit'
import { QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { authReducer } from '@/store/auth/reducers'
import { tenantReducer } from '@/store/tenant/reducers'
import { initializeAuthAsync } from '@/store/auth/actions'
import { RouteGuard } from '@/components/auth/RouteGuard'
import { createTestQueryClient } from '@/test/utils'
import LoginForm from './LoginForm'

const { loginMock, verifyMFALoginMock, completeMock, fetchAccountMock } = vi.hoisted(() => ({
  loginMock: vi.fn(),
  verifyMFALoginMock: vi.fn(),
  completeMock: vi.fn(),
  fetchAccountMock: vi.fn(),
}))

vi.mock('@/services/api/auth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/auth')>('@/services/api/auth')
  return {
    ...actual,
    login: loginMock,
    verifyMFALogin: verifyMFALoginMock,
    completePasswordChangeLogin: completeMock,
    fetchAccount: fetchAccountMock,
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

function renderLogin(route: string) {
  const store = configureStore({ reducer: { auth: authReducer, tenant: tenantReducer } })
  store.dispatch(initializeAuthAsync.fulfilled(null, '', undefined))
  render(
    <Provider store={store}>
      <QueryClientProvider client={createTestQueryClient()}>
        <MemoryRouter initialEntries={[route]}>
          <RouteGuard>
            <Routes>
              <Route path="/login" element={<LoginForm />} />
              <Route path="*" element={<Where />} />
            </Routes>
          </RouteGuard>
        </MemoryRouter>
      </QueryClientProvider>
    </Provider>,
  )
  return store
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
    const store = renderLogin('/login?request_id=req-1')

    await signIn()

    expect(await screen.findByRole('heading', { name: 'Set a new password' })).toBeInTheDocument()
    // UIX-112: the step change moves focus to the new heading.
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Set a new password' })).toHaveFocus())
    expect(screen.queryByTestId('where')).not.toBeInTheDocument()
    expect(store.getState().auth.status).toBe('anonymous')
    expect(fetchAccountMock).not.toHaveBeenCalled()
  })

  it('after MFA: changes the password and continues with request_id, no second MFA', async () => {
    loginMock.mockResolvedValue({
      success: true,
      data: { mfa_required: true, mfa_challenge_token: 'ch', mfa_allowed_methods: ['totp'], mfa_totp_digits: 6 },
    })
    verifyMFALoginMock.mockResolvedValue({ success: true, data: { require_password_change: true, password_change_params: ticket } })
    completeMock.mockResolvedValue({ success: true, data: {} })
    fetchAccountMock.mockResolvedValue(account)
    const store = renderLogin('/login?request_id=req-1')

    const user = await signIn()
    await user.type(await screen.findByLabelText(/code/i), '123456')
    await user.click(screen.getByRole('button', { name: /verify/i }))

    expect(await screen.findByRole('heading', { name: 'Set a new password' })).toBeInTheDocument()
    expect(store.getState().auth.status).toBe('anonymous')

    await setNewPassword(user)

    await waitFor(() => expect(screen.getByTestId('where')).toHaveTextContent('/login-success?request_id=req-1'))
    expect(completeMock).toHaveBeenCalledWith({ new_password: 'N3w-Passw0rd!x' }, ticket)
    expect(loginMock).toHaveBeenCalledTimes(1)
    expect(verifyMFALoginMock).toHaveBeenCalledTimes(1)
    expect(store.getState().auth.status).toBe('authenticated')
  })
})
