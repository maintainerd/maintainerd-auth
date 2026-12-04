import { describe, expect, it, vi, beforeEach } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import ChangePasswordPage from './ChangePasswordPage'

const { changePasswordMock, forgotPasswordMock, showErrorMock } = vi.hoisted(() => ({
  changePasswordMock: vi.fn(),
  forgotPasswordMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock('@/services/api/account', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/account')>('@/services/api/account')
  return { ...actual, changePassword: changePasswordMock }
})

vi.mock('@/services/api/auth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/auth')>('@/services/api/auth')
  return { ...actual, forgotPassword: forgotPasswordMock }
})

// The page reads the signed-in account from the one place that holds it.
vi.mock('@/hooks/useAuth', () => ({
  useAuth: () => ({ account: { email: 'ada@example.com' } }),
}))

vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({ currentTenant: null, getCurrentTenant: () => null }),
}))

vi.mock('@/hooks/useToast', () => ({
  useToast: () => ({ showError: showErrorMock, showSuccess: vi.fn() }),
}))

function renderPage() {
  return renderWithProviders(<ChangePasswordPage />, {
    route: '/account/security/password',
    path: '/account/security/password',
  })
}

describe('ChangePasswordPage reset-link fallback', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('sends the reset link to the signed-in account', async () => {
    const user = userEvent.setup()
    forgotPasswordMock.mockResolvedValue(undefined)
    renderPage()

    await user.click(screen.getByRole('button', { name: 'Forgot your current password?' }))
    await user.click(screen.getByRole('button', { name: 'Send password reset link' }))

    expect(forgotPasswordMock).toHaveBeenCalledWith({ email: 'ada@example.com' })
    expect(await screen.findByRole('status')).toHaveTextContent('Check your email for a password reset link.')
  })

  // A flow error renders next to the action, never as a toast (UIX-111).
  it('shows a failed send inline', async () => {
    const user = userEvent.setup()
    forgotPasswordMock.mockRejectedValue(new Error('Too many requests'))
    renderPage()

    await user.click(screen.getByRole('button', { name: 'Forgot your current password?' }))
    await user.click(screen.getByRole('button', { name: 'Send password reset link' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Too many requests')
    expect(showErrorMock).not.toHaveBeenCalled()
  })
})
