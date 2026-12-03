import { describe, it, expect, vi } from 'vitest'
import { screen, fireEvent } from '@testing-library/react'
import { renderWithProviders } from '@/test/utils'
import { StepUpDialog } from './StepUpDialog'

vi.mock('@/store/hooks', () => ({
  useAppSelector: (select: (s: unknown) => unknown) => select({ tenant: { identityUrl: 'https://acme.identity.test' } }),
}))
vi.mock('@/services/api/mfa', () => ({
  issueStepUpChallenge: vi.fn().mockResolvedValue({ challenge_token: 'c', allowed_methods: [] }),
  fetchMFAStatus: vi.fn().mockResolvedValue({}),
  beginWebAuthnAuthentication: vi.fn(),
  sendStepUpSMS: vi.fn(),
  sendStepUpEmailOtp: vi.fn(),
  verifyStepUp: vi.fn(),
}))

describe('StepUpDialog (UIX-002)', () => {
  it('offers a way to set up a second factor when the account has none', async () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    renderWithProviders(<StepUpDialog open onOpenChange={() => {}} onVerified={() => {}} />)

    fireEvent.click(await screen.findByRole('button', { name: /set up a second factor/i }))
    expect(open).toHaveBeenCalledWith('https://acme.identity.test/account/mfa', '_blank', 'noopener,noreferrer')
  })
})
