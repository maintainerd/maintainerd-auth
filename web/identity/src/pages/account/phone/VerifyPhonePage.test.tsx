import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import VerifyPhonePage from './VerifyPhonePage'

const mocks = vi.hoisted(() => ({ send: vi.fn(), verify: vi.fn(), refresh: vi.fn(), account: {} as { phone?: string; phone_verified?: boolean } }))
vi.mock('@/services/api/account', async () => ({
  ...(await vi.importActual<typeof import('@/services/api/account')>('@/services/api/account')),
  sendPhoneVerification: mocks.send,
  verifyPhone: mocks.verify,
}))
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ account: mocks.account, refreshAccount: mocks.refresh }) }))
vi.mock('@/components/layout/AccountLayout', () => ({ default: ({ children }: { children: React.ReactNode }) => children }))

const show = () => {
  renderWithProviders(<VerifyPhonePage />, { route: '/account/phone', path: '/account/phone' })
  return userEvent.setup()
}
const phone = () => screen.getByRole('textbox', { name: 'Phone number' })

beforeEach(() => {
  vi.clearAllMocks()
  mocks.account = {}
  mocks.send.mockResolvedValue(undefined)
  mocks.verify.mockResolvedValue(undefined)
})

describe('VerifyPhonePage', () => {
  it('sends a code with Enter, checks it, and reads the account again', async () => {
    const user = show()
    await user.type(phone(), '+15551234567{Enter}')
    expect(mocks.send).toHaveBeenCalledWith('+15551234567')
    await user.type(await screen.findByRole('textbox', { name: 'Verification code' }), '123456')
    expect(phone()).toBeDisabled()
    await user.click(screen.getByRole('button', { name: 'Verify' }))
    await vi.waitFor(() => expect(mocks.refresh).toHaveBeenCalled())
    expect(mocks.verify).toHaveBeenCalledWith('+15551234567', '123456')
    expect(screen.queryByRole('textbox', { name: 'Verification code' })).not.toBeInTheDocument()
  })

  it('asks for the country code before it sends anything (AUN-033)', async () => {
    const user = show()
    await user.type(phone(), '5551234567{Enter}')
    expect(screen.getByRole('alert')).toHaveTextContent('country code')
    expect(mocks.send).not.toHaveBeenCalled()
    await user.type(phone(), '1')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('says on the field why a code could not be sent or is wrong, and starts over with another number', async () => {
    mocks.send.mockRejectedValueOnce(new Error('Too many codes'))
    const user = show()
    await user.type(phone(), '+15551234567{Enter}')
    expect(await screen.findByRole('alert')).toHaveTextContent('Too many codes')
    await user.click(screen.getByRole('button', { name: 'Send code' }))
    mocks.verify.mockRejectedValueOnce(new Error('Wrong code'))
    await user.type(await screen.findByRole('textbox', { name: 'Verification code' }), '000000{Enter}')
    expect(await screen.findByRole('alert')).toHaveTextContent('Wrong code')
    await user.click(screen.getByRole('button', { name: 'Resend' }))
    expect(mocks.send).toHaveBeenCalledTimes(3)
    await user.click(screen.getByRole('button', { name: 'Use another number' }))
    expect(phone()).toBeEnabled()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('shows a verified number as such until one asks to change it', async () => {
    mocks.account = { phone: '+15551234567', phone_verified: true }
    const user = show()
    expect(screen.getByRole('status')).toHaveTextContent('+15551234567')
    await user.click(screen.getByRole('button', { name: 'Change number' }))
    expect(phone()).toHaveValue('')
  })
})
