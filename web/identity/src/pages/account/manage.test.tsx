import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import * as account from '@/services/api/account'
import type { TrustedDevice, UserProfile } from '@/services/api/account'
import * as mfa from '@/services/api/mfa'
import type { MFAStatusResponse } from '@/services/api/mfa'
import AccountDevicesPage from './devices/AccountDevicesPage'
import AccountProfilesPage from './profiles/AccountProfilesPage'
import SMSSetupPage from './mfa/SMSSetupPage'
import EmailOtpSetupPage from './mfa/EmailOtpSetupPage'
import PasskeySetupPage from './mfa/PasskeySetupPage'

vi.mock('@/services/api/account', { spy: true })
vi.mock('@/services/api/mfa', { spy: true })
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ logout: vi.fn(), account: { email: 'olga@globex.test' } }) }))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))

const open = (page: React.ReactElement) => {
  renderWithProviders(page, { route: '/account/x', path: '/account/x' })
  return userEvent.setup()
}
const factors = (status: object) => vi.mocked(mfa.fetchMFAStatus).mockResolvedValue(status as MFAStatusResponse)

describe('what the account pages take away is asked for first', () => {
  beforeEach(() => vi.clearAllMocks())

  it('a trusted device', async () => {
    vi.mocked(account.fetchTrustedDevices).mockResolvedValue([
      { uuid: 'd1', current: true, user_agent: 'Mozilla/5.0 (Windows) Firefox/1', location: 'Manila', ip_address: '203.0.113.4', trusted_until: '2027-01-01T00:00:00Z' } as unknown as TrustedDevice,
    ])
    vi.mocked(account.revokeTrustedDevice).mockResolvedValue(undefined)
    const user = open(<AccountDevicesPage />)

    await user.click(await screen.findByRole('button', { name: 'Revoke' }))
    await user.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(account.revokeTrustedDevice).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Revoke' }))
    await user.click(screen.getByRole('button', { name: 'Confirm revoke' }))
    await waitFor(() => expect(vi.mocked(account.revokeTrustedDevice).mock.calls[0][0]).toBe('d1'))
  })

  it('a profile, and never the default one', async () => {
    vi.mocked(account.fetchProfiles).mockResolvedValue([
      { profile_id: 'p1', display_name: 'Olga', is_default: true, birthdate: '1990-02-03' },
      { profile_id: 'p2', first_name: 'Work', last_name: 'Me', is_default: false, email: 'w@globex.test' },
    ] as UserProfile[])
    vi.mocked(account.setDefaultProfile).mockResolvedValue({} as UserProfile)
    vi.mocked(account.deleteProfile).mockResolvedValue(undefined)
    const user = open(<AccountProfilesPage />)
    const menu = async (n: number) => user.click((await screen.findAllByRole('button', { name: 'Open menu' }))[n])

    await menu(0)
    expect(screen.queryByRole('menuitem', { name: 'Delete' })).not.toBeInTheDocument()
    await user.keyboard('{Escape}')
    await menu(1)
    await user.click(screen.getByRole('menuitem', { name: 'Set as default' }))
    await waitFor(() => expect(vi.mocked(account.setDefaultProfile).mock.calls[0][0]).toBe('p2'))
    await menu(1)
    await user.click(screen.getByRole('menuitem', { name: 'Delete' }))
    const dialog = await screen.findByRole('dialog')
    expect(dialog).toHaveTextContent('Work Me')
    await user.click(within(dialog).getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(vi.mocked(account.deleteProfile).mock.calls[0][0]).toBe('p2'))
  })

  it('a passkey', async () => {
    factors({ webauthn_keys: [{ credential_id: 'c1', name: 'YubiKey', transport: 'usb' }] })
    vi.mocked(mfa.deleteWebAuthnCredential).mockResolvedValue(undefined)
    const user = open(<PasskeySetupPage />)

    await user.click(await screen.findByRole('button', { name: 'Remove passkey YubiKey' }))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: /Remove/ }))
    await waitFor(() => expect(vi.mocked(mfa.deleteWebAuthnCredential).mock.calls[0][0]).toBe('c1'))
  })

  it('codes by text message and by email', async () => {
    factors({ is_sms_available: true, is_email_otp_available: true })
    vi.mocked(mfa.disableSMS).mockResolvedValue(undefined)
    vi.mocked(mfa.disableEmailOtp).mockResolvedValue(undefined)
    for (const [page, removed] of [[<SMSSetupPage />, mfa.disableSMS], [<EmailOtpSetupPage />, mfa.disableEmailOtp]] as const) {
      const user = open(page)
      await user.click(await screen.findByRole('button', { name: /^Remove (SMS|Email)/ }))
      expect(removed).not.toHaveBeenCalled()
      await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: /Remove/ }))
      await waitFor(() => expect(removed).toHaveBeenCalledTimes(1))
    }
  })
})

describe('codes by text message', () => {
  it('need a country code, and are switched on with the code that arrives', async () => {
    factors({})
    vi.mocked(mfa.beginSMSEnrollment).mockResolvedValue(undefined)
    vi.mocked(mfa.verifySMSEnrollment).mockRejectedValueOnce(new Error('Wrong code')).mockResolvedValue(undefined)
    const user = open(<SMSSetupPage />)

    const phone = await screen.findByLabelText(/Phone number/)
    await user.type(phone, '0917 555 0100{Enter}')
    expect(await screen.findByText(/Start with \+ and the country code/)).toBeInTheDocument()
    expect(mfa.beginSMSEnrollment).not.toHaveBeenCalled()
    await user.clear(phone)
    await user.type(phone, '+63 917 555 0100{Enter}')
    const code = await screen.findByLabelText(/Verification code/)
    expect(vi.mocked(mfa.beginSMSEnrollment).mock.calls[0][0]).toBe('+63 917 555 0100')
    await user.type(code, '12a3456{Enter}')
    expect(await screen.findByText('Wrong code')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Back' }))
    expect(await screen.findByLabelText(/Phone number/)).toHaveValue('+63 917 555 0100')
  })
})
