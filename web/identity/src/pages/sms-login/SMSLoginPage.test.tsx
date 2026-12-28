/**
 * UIX-102: SMS sign-in asks for cookie delivery and finishes like a password
 * login (back to the relying party with request_id).
 */
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import SMSLoginPage from './SMSLoginPage'

const { postMock, refreshAccountMock, navigateMock } = vi.hoisted(() => ({
  postMock: vi.fn(),
  refreshAccountMock: vi.fn(),
  navigateMock: vi.fn(),
}))

vi.mock('@/services/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/client')>('@/services/api/client')
  return { ...actual, post: postMock }
})
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ refreshAccount: refreshAccountMock, completeMFALogin: vi.fn() }) }))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))
vi.mock('react-router-dom', async () => {
  const actual = await vi.importActual<typeof import('react-router-dom')>('react-router-dom')
  return { ...actual, useNavigate: () => navigateMock }
})

const account = {
  user_id: 'u1',
  email: 'user@example.com',
  email_verified: true,
  profiles: [{ profile_id: 'p1', first_name: 'T', display_name: 'T', default: true }],
  roles: [],
  permissions: [],
}

describe('SMSLoginPage (UIX-102)', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
  })

  it('verifies with cookie delivery and continues the authorize request', async () => {
    const user = userEvent.setup()
    postMock.mockResolvedValue({ success: true, data: {} })
    refreshAccountMock.mockResolvedValue(account)
    renderWithProviders(<SMSLoginPage />, { route: '/sms-login?client_id=app&request_id=req-1', path: '/sms-login' })

    await user.type(screen.getByLabelText(/phone number/i), '+15550001111{Enter}')
    await user.type(await screen.findByLabelText(/verification code/i), '123456{Enter}')

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith('/login-success?request_id=req-1', { replace: true }))
    const verifyCall = postMock.mock.calls.find(([url]) => String(url).startsWith('/sms-login/verify'))
    expect(verifyCall?.[2]).toEqual({ headers: { 'X-Token-Delivery': 'cookie' } })
  })

  it('shows the MFA step when the code answers mfa_required', async () => {
    const user = userEvent.setup()
    postMock.mockImplementation(async (url: string) => url.startsWith('/sms-login/verify')
      ? { success: true, data: { mfa_required: true, mfa_challenge_token: 'ch', mfa_allowed_methods: ['totp'], mfa_totp_digits: 8 } }
      : { success: true })
    renderWithProviders(<SMSLoginPage />, { route: '/sms-login?client_id=app', path: '/sms-login' })

    await user.type(screen.getByLabelText(/phone number/i), '+15550001111{Enter}')
    await user.type(await screen.findByLabelText(/verification code/i), '123456{Enter}')

    expect(await screen.findByRole('heading', { name: 'Two-step verification' })).toBeInTheDocument()
    expect(refreshAccountMock).not.toHaveBeenCalled()
  })

  it('explains a number that is none, and lets the person correct one', async () => {
    const user = userEvent.setup()
    postMock.mockResolvedValue({ success: true, data: {} })
    renderWithProviders(<SMSLoginPage />, { route: '/sms-login', path: '/sms-login' })
    const phone = screen.getByLabelText(/phone number/i)
    await user.type(phone, '0917{Enter}')
    expect(await screen.findByText(/Enter a phone number with country code/)).toBeInTheDocument()
    expect(postMock).not.toHaveBeenCalled()
    await user.clear(phone)
    await user.type(phone, '+15550001111{Enter}')
    await user.click(await screen.findByRole('button', { name: 'Use a different number' }))
    expect(screen.getByLabelText(/phone number/i)).toBeEnabled()
    expect(screen.queryByLabelText(/verification code/i)).not.toBeInTheDocument()
  })

  it('shows a refused code inline', async () => {
    const user = userEvent.setup()
    postMock.mockImplementation(async (url: string) => {
      if (url.startsWith('/sms-login/verify')) throw new Error('invalid or expired code')
      return { success: true }
    })
    renderWithProviders(<SMSLoginPage />, { route: '/sms-login?client_id=app', path: '/sms-login' })

    await user.type(screen.getByLabelText(/phone number/i), '+15550001111{Enter}')
    await user.type(await screen.findByLabelText(/verification code/i), '123456{Enter}')

    expect(await screen.findByRole('alert')).toHaveTextContent('invalid or expired code')
  })
})
