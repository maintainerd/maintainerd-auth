/**
 * UIX-249: the verification code is six digits, typed or pasted, and every
 * error is a catalog sentence rather than the validator's default.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import VerifyEmailPage from './VerifyEmailPage'

const { verifyMock, resendMock } = vi.hoisted(() => ({ verifyMock: vi.fn(), resendMock: vi.fn() }))

vi.mock('@/hooks/useEmailVerification', () => ({
  useVerifyEmail: () => ({ mutateAsync: verifyMock }),
  useResendEmailVerification: () => ({ mutateAsync: resendMock }),
}))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ isAuthenticated: false, refreshAccount: vi.fn() }) }))
vi.mock('@/hooks/useToast', () => ({ useToast: () => ({ showSuccess: vi.fn() }) }))

function setup() {
  renderWithProviders(<VerifyEmailPage />, { route: '/email-verification', path: '/email-verification' })
  return { user: userEvent.setup(), field: screen.getByLabelText(/verification code/i) }
}

describe('VerifyEmailPage code field', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    sessionStorage.setItem('register_email', 'a@example.com')
  })

  it('keeps digits only and stops at six', async () => {
    const { user, field } = setup()
    await user.type(field, '12ab3456789')
    expect(field).toHaveValue('123456')
    expect(field).toHaveAttribute('inputmode', 'numeric')
    expect(field).toHaveAttribute('maxlength', '6')
  })

  it('refuses a short code with a catalog sentence, not the validator default', async () => {
    const { user, field } = setup()
    await user.type(field, '12345')
    await user.click(screen.getByRole('button', { name: 'Verify email' }))
    expect(await screen.findByText('Enter the 6-digit code from your email')).toBeInTheDocument()
    expect(screen.queryByText(/at least 6 characters/)).not.toBeInTheDocument()
    expect(verifyMock).not.toHaveBeenCalled()
  })

  it('sends six digits', async () => {
    verifyMock.mockResolvedValueOnce(undefined)
    const { user, field } = setup()
    await user.type(field, '654321')
    await user.click(screen.getByRole('button', { name: 'Verify email' }))
    expect(verifyMock).toHaveBeenCalledWith({ email: 'a@example.com', otp: '654321' })
  })

  // Without it the server drops the number that the sign-up asked for (IDP-055).
  it('repeats the phone number of the sign-up, once', async () => {
    sessionStorage.setItem('register_phone', '+639175550142')
    verifyMock.mockResolvedValueOnce(undefined)
    const { user, field } = setup()
    await user.type(field, '654321')
    await user.click(screen.getByRole('button', { name: 'Verify email' }))
    expect(verifyMock).toHaveBeenCalledWith({ email: 'a@example.com', otp: '654321', phone: '+639175550142' })
    await waitFor(() => expect(sessionStorage.getItem('register_phone')).toBeNull())
  })
})

describe('VerifyEmailPage reached from the login page (UIX-336)', () => {
  const entry = { pathname: '/email-verification', state: { sendCode: true } }
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    resendMock.mockResolvedValue(undefined)
  })

  it('sends the code it asks for', async () => {
    sessionStorage.setItem('register_email', 'a@example.com')
    render(<MemoryRouter initialEntries={[entry]}><VerifyEmailPage /></MemoryRouter>)
    await waitFor(() => expect(resendMock).toHaveBeenCalledWith('a@example.com'))
    expect(resendMock).toHaveBeenCalledTimes(1)
  })

  it('asks for the address when the sign-in used a username', async () => {
    const user = userEvent.setup()
    render(<MemoryRouter initialEntries={[entry]}><VerifyEmailPage /></MemoryRouter>)
    expect(resendMock).not.toHaveBeenCalled()

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'nope')
    await user.click(screen.getByRole('button', { name: 'Send code' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Enter a valid email address')

    await user.clear(screen.getByRole('textbox', { name: /email/i }))
    await user.type(screen.getByRole('textbox', { name: /email/i }), 'maya@example.com')
    await user.click(screen.getByRole('button', { name: 'Send code' }))
    expect(await screen.findByLabelText(/verification code/i)).toBeInTheDocument()
    expect(resendMock).toHaveBeenCalledWith('maya@example.com')
  })
})
