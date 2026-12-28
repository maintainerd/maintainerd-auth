import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { issueStepUpChallenge } from '@/services/api/mfa'
import { StepUpDialog } from './StepUpDialog'

const { showErrorMock } = vi.hoisted(() => ({ showErrorMock: vi.fn() }))

vi.mock('@/hooks/useToast', () => ({
  useToast: () => ({ showError: showErrorMock, showSuccess: vi.fn() }),
}))

vi.mock('@/services/api/mfa', () => ({
  issueStepUpChallenge: vi.fn().mockResolvedValue({ challenge_token: 'c1', allowed_methods: ['totp'] }),
  verifyStepUp: vi.fn().mockRejectedValue(new Error('That code is incorrect.')),
  fetchMFAStatus: vi.fn().mockResolvedValue({ totp_digits: 6 }),
  sendStepUpSMS: vi.fn(),
  sendStepUpEmailOtp: vi.fn(),
  beginWebAuthnAuthentication: vi.fn(),
}))

describe('StepUpDialog (UIX-111)', () => {
  it('shows a wrong code next to the code, not as a toast', async () => {
    const user = userEvent.setup()
    renderWithProviders(<StepUpDialog open onOpenChange={() => {}} onVerified={() => {}} />, { route: '/', path: '/' })

    await user.type(await screen.findByLabelText(/code/i), '123456')
    await user.click(screen.getByRole('button', { name: 'Verify' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('That code is incorrect.')
    expect(showErrorMock).not.toHaveBeenCalled()
  })

  it('offers a way to set up a second factor when the account has none (UIX-335)', async () => {
    vi.mocked(issueStepUpChallenge).mockRejectedValueOnce(Object.assign(new Error('none'), { code: 'no_second_factor' }))
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    renderWithProviders(<StepUpDialog open onOpenChange={() => {}} onVerified={() => {}} />, { route: '/', path: '/' })

    await userEvent.setup().click(await screen.findByRole('button', { name: /set up a second factor/i }))
    expect(open).toHaveBeenCalledWith('/account/mfa', '_blank', 'noopener,noreferrer')
    expect(showErrorMock).not.toHaveBeenCalled()
  })
})
