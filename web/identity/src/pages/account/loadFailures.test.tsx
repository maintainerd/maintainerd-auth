import type { ReactElement } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import * as account from '@/services/api/account'
import * as mfa from '@/services/api/mfa'
import AccountSessionsPage from './sessions/AccountSessionsPage'
import AccountDevicesPage from './devices/AccountDevicesPage'
import AccountProfilesPage from './profiles/AccountProfilesPage'
import ProfileFormPage from './profiles/ProfileFormPage'
import AccountSettingsPage from './settings/AccountSettingsPage'
import { ConsentsCard } from './data/ConsentsCard'
import TOTPSetupPage from './mfa/TOTPSetupPage'
import SMSSetupPage from './mfa/SMSSetupPage'
import EmailOtpSetupPage from './mfa/EmailOtpSetupPage'
import PasskeySetupPage from './mfa/PasskeySetupPage'

vi.mock('@/services/api/account', { spy: true })
vi.mock('@/services/api/mfa', { spy: true })
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ logout: vi.fn(), account: null }) }))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))

// "No active sessions" after a failed request is a false statement about
// somebody's account (UIX-356).
describe('an account page that could not load', () => {
  beforeEach(() => vi.clearAllMocks())

  const cases: [string, ReactElement, ReturnType<typeof vi.fn>, unknown, RegExp][] = [
    ['sessions', <AccountSessionsPage />, vi.mocked(account.fetchSessions), [], /No active sessions/],
    ['devices', <AccountDevicesPage />, vi.mocked(account.fetchTrustedDevices), [], /No trusted devices/],
    ['profiles', <AccountProfilesPage />, vi.mocked(account.fetchProfiles), [], /No profiles/],
    ['one profile', <ProfileFormPage />, vi.mocked(account.fetchProfiles), [], /not found/i],
    ['consents', <ConsentsCard />, vi.mocked(account.fetchConsents), [], /No consent|not recorded|have not/i],
    ['preferences', <AccountSettingsPage />, vi.mocked(account.fetchUserSettings), {}, /Timezone/i],
    ['authenticator', <TOTPSetupPage />, vi.mocked(mfa.fetchMFAStatus), {}, /Set up|Scan/i],
    ['text message', <SMSSetupPage />, vi.mocked(mfa.fetchMFAStatus), {}, /Phone number/i],
    ['email code', <EmailOtpSetupPage />, vi.mocked(mfa.fetchMFAStatus), {}, /Email/i],
    ['passkeys', <PasskeySetupPage />, vi.mocked(mfa.fetchMFAStatus), {}, /Add one below|No passkeys|passkey/i],
  ]

  it.each(cases)('%s: says so, and tries again', async (_name, page, load, empty, emptyText) => {
    load.mockRejectedValue(new Error('down'))
    renderWithProviders(page, { route: '/account/x/1', path: '/account/x/:profileId' })

    expect(await screen.findByRole('alert')).toHaveTextContent('This could not be loaded.')
    load.mockResolvedValue(empty)
    await userEvent.setup().click(screen.getByRole('button', { name: 'Try again' }))

    expect((await screen.findAllByText(emptyText)).length).toBeGreaterThan(0)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})
