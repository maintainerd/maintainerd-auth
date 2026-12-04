/**
 * UIX-113: the reset form knows which account the link resets, so password
 * managers get a username and the checklist runs the server's context rule.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { renderWithProviders } from '@/test/utils'
import ResetPasswordForm from './ResetPasswordForm'
import type { PasswordConfigPublic } from '@/services/api/tenants/types'

const { contextMock, checkPasswordMock } = vi.hoisted(() => ({
  contextMock: vi.fn(),
  checkPasswordMock: vi.fn(),
}))

vi.mock('@/services/api/auth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/auth')>('@/services/api/auth')
  return { ...actual, fetchResetPasswordContext: contextMock, checkPassword: checkPasswordMock }
})

const config: PasswordConfigPublic = {
  min_length: 12, max_length: 128,
  require_uppercase: false, require_lowercase: false, require_number: false, require_symbol: false,
  min_strength_score: 2, reject_common_passwords: true, check_hibp: false,
}
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ resetPassword: vi.fn() }) }))
vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({ getCurrentTenant: () => ({ password_config: config }), currentTenant: null }),
}))

const route = '/reset-password?client_id=identity&expires=1234567890&sig=signed&token=opaque'

describe('ResetPasswordForm account context', () => {
  beforeEach(() => vi.clearAllMocks())

  it('fills the hidden username and checks the password against the account', async () => {
    contextMock.mockResolvedValue({ username: 'jdoe', email: 'jdoe@example.com' })
    checkPasswordMock.mockResolvedValue({ valid: true, strength_score: 4, min_strength_score: 2 })
    const { container } = renderWithProviders(<ResetPasswordForm />, { route, path: '/reset-password' })

    expect(await screen.findByText('jdoe@example.com')).toBeInTheDocument()
    expect(contextMock).toHaveBeenCalledWith({
      client_id: 'identity', tenant_id: undefined, expires: '1234567890', sig: 'signed', token: 'opaque', request_id: undefined,
    })
    const hidden = container.querySelector('input[autocomplete="username"]') as HTMLInputElement
    expect(hidden.value).toBe('jdoe')

    fireEvent.change(screen.getByLabelText(/^New password/), { target: { value: 'correct-horse-battery' } })
    await waitFor(() => expect(checkPasswordMock).toHaveBeenCalledWith({
      password: 'correct-horse-battery', email: 'jdoe@example.com', username: 'jdoe',
    }))
  })

  it('shows the invalid-link page when the server refuses the link', async () => {
    contextMock.mockRejectedValue(Object.assign(new Error('Invalid or expired reset link'), { status: 401 }))
    renderWithProviders(<ResetPasswordForm />, { route, path: '/reset-password' })

    expect(await screen.findByRole('heading', { name: 'Invalid reset link' })).toBeInTheDocument()
  })

  it('keeps the form when the lookup fails for another reason', async () => {
    contextMock.mockRejectedValue(Object.assign(new Error('Too many requests'), { status: 429 }))
    renderWithProviders(<ResetPasswordForm />, { route, path: '/reset-password' })

    await waitFor(() => expect(contextMock).toHaveBeenCalled())
    expect(screen.getByRole('heading', { name: 'Reset your password' })).toBeInTheDocument()
  })
})
