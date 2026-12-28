import { describe, it, expect, vi, beforeEach } from 'vitest'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { StepUpDialog } from './StepUpDialog'

const mfa = vi.hoisted(() => ({
  issueStepUpChallenge: vi.fn(),
  fetchMFAStatus: vi.fn(),
  beginWebAuthnAuthentication: vi.fn(),
  sendStepUpSMS: vi.fn(),
  sendStepUpEmailOtp: vi.fn(),
  verifyStepUp: vi.fn(),
}))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ identityUrl: 'https://acme.identity.test' }) }))
vi.mock('@/services/api/mfa', () => mfa)

describe('StepUpDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mfa.fetchMFAStatus.mockResolvedValue({})
  })

  it('offers a way to set up a second factor when the account has none (UIX-002)', async () => {
    mfa.issueStepUpChallenge.mockRejectedValue(Object.assign(new Error('no second factor is set up on this account'), { code: 'no_second_factor' }))
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    renderWithProviders(<StepUpDialog open onOpenChange={() => {}} onVerified={() => {}} />)

    fireEvent.click(await screen.findByRole('button', { name: /set up a second factor/i }))
    expect(open).toHaveBeenCalledWith('https://acme.identity.test/account/mfa', '_blank', 'noopener,noreferrer')
  })

  it('asks again when the person comes back with a second factor (UIX-335)', async () => {
    mfa.issueStepUpChallenge.mockRejectedValueOnce(Object.assign(new Error('none'), { code: 'no_second_factor' }))
    renderWithProviders(<StepUpDialog open onOpenChange={() => {}} onVerified={() => {}} />)
    await screen.findByRole('button', { name: /set up a second factor/i })

    mfa.issueStepUpChallenge.mockResolvedValue({ challenge_token: 'c', allowed_methods: ['totp'] })
    fireEvent.focus(window)
    expect(await screen.findByRole('textbox')).toBeInTheDocument()
  })

  it('settles the gated request when the challenge fails (UIX-335)', async () => {
    mfa.issueStepUpChallenge.mockRejectedValue(new Error('down'))
    const cancel = vi.fn()
    renderWithProviders(<StepUpDialog open onOpenChange={() => {}} onVerified={() => {}} onCancel={cancel} />)
    await waitFor(() => expect(cancel).toHaveBeenCalled())
  })

  it('labels the method choice and reports a failed verify inline, tied to the code field (UIX-017)', async () => {
    mfa.issueStepUpChallenge.mockResolvedValue({ challenge_token: 'c', allowed_methods: ['totp', 'backup_code'] })
    mfa.verifyStepUp.mockRejectedValue(new Error('Invalid code'))
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<StepUpDialog open onOpenChange={() => {}} onVerified={() => {}} />)

    const group = await screen.findByRole('radiogroup', { name: 'Verification method' })
    expect(group).toBeInTheDocument()
    expect(screen.getAllByRole('radio')[0]).toHaveAttribute('aria-checked', 'true')

    await user.type(screen.getByRole('textbox'), '123456')
    await user.click(screen.getByRole('button', { name: 'Verify' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('Invalid code')
    expect(screen.getByRole('textbox')).toHaveAttribute('aria-describedby', 'stepup-error')
    expect(screen.getByRole('textbox')).toHaveAttribute('aria-invalid', 'true')
  })
})
