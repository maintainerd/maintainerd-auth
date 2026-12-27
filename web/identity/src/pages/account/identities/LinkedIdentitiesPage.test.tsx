import { expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import * as account from '@/services/api/account'
import * as oauth from '@/services/api/oauth'
import LinkedIdentitiesPage from './LinkedIdentitiesPage'

vi.mock('@/services/api/account', { spy: true })
vi.mock('@/services/api/oauth', { spy: true })
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ logout: vi.fn(), account: null }) }))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))
vi.mock('@/utils/clientContext', async () => ({
  ...(await vi.importActual<typeof import('@/utils/clientContext')>('@/utils/clientContext')),
  resolvePublicAuthContext: () => ({ clientId: 'c1' }),
}))

// UIX-358: two providers can be of one type, and an external Maintainerd has the
// type of the built-in one.
it('names each provider and only keeps the built-in one from being disconnected', async () => {
  vi.mocked(account.fetchLinkedIdentities).mockResolvedValue([
    { identity_id: 'i1', provider: 'maintainerd', provider_name: 'Built-in Authentication System', is_default: true },
    { identity_id: 'i2', provider: 'maintainerd', provider_name: 'Acme staff', is_default: false, email: 'nina@acme.test' },
  ])
  vi.mocked(account.unlinkIdentity).mockResolvedValue(undefined)
  vi.mocked(oauth.fetchOAuthConnections).mockResolvedValue({
    connections: [
      { provider: 'maintainerd', display_name: 'Acme staff' },
      { provider: 'maintainerd', display_name: 'Initech staff' },
    ],
  } as Awaited<ReturnType<typeof oauth.fetchOAuthConnections>>)
  const user = userEvent.setup()
  renderWithProviders(<LinkedIdentitiesPage />, { route: '/account/identities', path: '/account/identities' })

  expect(await screen.findByText('Username and password')).toBeInTheDocument()
  expect(screen.getAllByRole('button', { name: /^Disconnect/ })).toHaveLength(1)
  await user.click(screen.getByRole('button', { name: 'Disconnect Acme staff' }))
  expect(account.unlinkIdentity).not.toHaveBeenCalled()
  await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'Disconnect' }))
  await waitFor(() => expect(vi.mocked(account.unlinkIdentity).mock.calls[0][0]).toBe('i2'))

  await user.click(screen.getByRole('button', { name: /Add account/ }))
  expect(await screen.findByRole('button', { name: /Initech staff/ })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Connect Acme staff' })).not.toBeInTheDocument()
})
