/**
 * UIX-107 / UIX-112: a throttled resend keeps the MFA step on screen with a
 * countdown, errors are inline, and Enter submits the code.
 */
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { ApiError } from '@/services/api/client'
import { LoginMFAStep } from './LoginMFAStep'

const { sendSMSMock, completeMock } = vi.hoisted(() => ({ sendSMSMock: vi.fn(), completeMock: vi.fn() }))

vi.mock('@/services/api/auth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/auth')>('@/services/api/auth')
  return { ...actual, sendMFALoginSMS: sendSMSMock }
})
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ completeMFALogin: completeMock }) }))

function renderStep(methods = ['sms']) {
  const onVerified = vi.fn()
  renderWithProviders(
    <LoginMFAStep challengeToken="ch" allowedMethods={methods} onVerified={onVerified} onCancel={vi.fn()} />,
    { route: '/login', path: '/login' },
  )
  return { onVerified }
}

describe('LoginMFAStep', () => {
  beforeEach(() => vi.clearAllMocks())

  it('a 429 on resend keeps the step with an inline error and a countdown', async () => {
    const user = userEvent.setup()
    sendSMSMock.mockRejectedValue(new ApiError({ message: 'Too many attempts. Wait 20 seconds and try again.', status: 429, code: 'rate_limited', retryAfter: 20 }))
    renderStep()

    await user.click(screen.getByRole('button', { name: 'Send code to my phone' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Too many attempts')
    expect(screen.getByRole('status')).toHaveTextContent('20 seconds')
    expect(screen.getByRole('button', { name: 'Send code to my phone' })).toBeDisabled()
    expect(screen.getByLabelText(/code/i)).toBeInTheDocument()
  })

  it('Enter submits the code', async () => {
    const user = userEvent.setup()
    completeMock.mockResolvedValue({ account: null })
    const { onVerified } = renderStep(['totp'])

    await user.type(screen.getByLabelText(/code/i), '123456{Enter}')

    await waitFor(() => expect(onVerified).toHaveBeenCalled())
    expect(completeMock).toHaveBeenCalledWith('ch', 'totp', { code: '123456' }, undefined, undefined, false)
  })
})
