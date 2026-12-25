/**
 * UIX-249: the verification code is six digits, typed or pasted, and every
 * error is a catalog sentence rather than the validator's default.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import VerifyEmailPage from './VerifyEmailPage'

const { verifyMock } = vi.hoisted(() => ({ verifyMock: vi.fn() }))

vi.mock('@/hooks/useEmailVerification', () => ({
  useVerifyEmail: () => ({ mutateAsync: verifyMock }),
  useResendEmailVerification: () => ({ mutateAsync: vi.fn() }),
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
})
