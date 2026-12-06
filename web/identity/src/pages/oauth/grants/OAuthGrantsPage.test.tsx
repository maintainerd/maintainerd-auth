/**
 * The connected-applications page (TST-022: every pages/oauth/* page has a
 * negative test): it lists the consent grants, revokes one, and reports a
 * failed load or a failed revoke without dropping the grant.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { ApiError } from '@/services/api/client'
import OAuthGrantsPage from './OAuthGrantsPage'

const { listMock, revokeMock, showErrorMock, showSuccessMock } = vi.hoisted(() => ({
  listMock: vi.fn(),
  revokeMock: vi.fn(),
  showErrorMock: vi.fn(),
  showSuccessMock: vi.fn(),
}))

vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return { ...actual, listOAuthConsentGrants: listMock, revokeOAuthConsentGrant: revokeMock }
})
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ account: { email: 'ada@example.com' } }) }))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null, getCurrentTenant: () => null }) }))
vi.mock('@/hooks/useToast', () => ({ useToast: () => ({ showError: showErrorMock, showSuccess: showSuccessMock }) }))

const grants = [
  { consent_grant_id: 'g1', client_name: 'Storefront', scopes: ['openid', 'x-custom'] },
  { consent_grant_id: 'g2', client_name: 'Reports', scopes: ['email'] },
]

const open = () => renderWithProviders(<OAuthGrantsPage />, { route: '/oauth/grants', path: '/oauth/grants' })

describe('OAuthGrantsPage', () => {
  beforeEach(() => vi.clearAllMocks())

  it('lists each grant with its scopes, and revokes one', async () => {
    listMock.mockResolvedValue(grants)
    revokeMock.mockResolvedValue(undefined)
    const user = userEvent.setup()
    open()

    expect(await screen.findByText('Storefront')).toBeInTheDocument()
    expect(screen.getByText('Reports')).toBeInTheDocument()
    // A scope with no description is shown by its raw name.
    expect(screen.getByTitle('x-custom')).toHaveTextContent('x-custom')

    await user.click(screen.getByRole('button', { name: 'Revoke access for Storefront' }))
    expect(revokeMock).toHaveBeenCalledWith('g1')
    expect(await screen.findByText('Reports')).toBeInTheDocument()
    expect(screen.queryByText('Storefront')).not.toBeInTheDocument()
    expect(showSuccessMock).toHaveBeenCalledWith('Access revoked')
  })

  it('says so when there are none', async () => {
    listMock.mockResolvedValue([])
    open()
    expect(await screen.findByText('No connected applications.')).toBeInTheDocument()
  })

  it('shows the server error when the list fails to load', async () => {
    listMock.mockRejectedValue(new ApiError({ message: 'Session expired.', status: 401 }))
    open()
    expect(within(await screen.findByRole('alert')).getByText('Session expired.')).toBeInTheDocument()
    expect(screen.queryByText('No connected applications.')).not.toBeInTheDocument()
  })

  it('keeps the grant and reports the error when a revoke fails', async () => {
    listMock.mockResolvedValue(grants)
    const failure = new ApiError({ message: 'Could not revoke.', status: 500 })
    revokeMock.mockRejectedValue(failure)
    const user = userEvent.setup()
    open()

    const button = await screen.findByRole('button', { name: 'Revoke access for Storefront' })
    await user.click(button)
    expect(showErrorMock).toHaveBeenCalledWith(failure)
    expect(screen.getByText('Storefront')).toBeInTheDocument()
    expect(button).toBeEnabled()
    expect(showSuccessMock).not.toHaveBeenCalled()
  })
})
