/**
 * UIX-108: device and CIBA approval show the server's record of the request
 * (application, permissions, binding message) before Approve; nothing from the
 * URL is trusted as display text.
 */
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import OAuthDevicePage from './OAuthDevicePage'
import OAuthCIBAPage from '@/pages/oauth/ciba/OAuthCIBAPage'

const { lookupDeviceMock, approveDeviceMock, lookupCIBAMock } = vi.hoisted(() => ({
  lookupDeviceMock: vi.fn(),
  approveDeviceMock: vi.fn(),
  lookupCIBAMock: vi.fn(),
}))

vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return {
    ...actual,
    lookupOAuthDevice: lookupDeviceMock,
    approveOAuthDevice: approveDeviceMock,
    lookupOAuthCIBA: lookupCIBAMock,
  }
})
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))

beforeEach(() => vi.clearAllMocks())

describe('OAuthDevicePage', () => {
  it('shows the application and permissions before Approve', async () => {
    const user = userEvent.setup()
    lookupDeviceMock.mockResolvedValue({ client_name: 'Living Room TV', client_id: 'tv', scopes: ['openid', 'offline_access'], expires_at: 0 })
    approveDeviceMock.mockResolvedValue(undefined)
    renderWithProviders(<OAuthDevicePage />, { route: '/device', path: '/device' })

    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument()
    await user.type(screen.getByLabelText('User code'), 'abcd-efgh{Enter}')

    expect(await screen.findByRole('heading', { name: 'Authorize Living Room TV' })).toBeInTheDocument()
    expect(screen.getByText(/Stay signed in/)).toBeInTheDocument()
    expect(lookupDeviceMock).toHaveBeenCalledWith('ABCD-EFGH')

    await user.click(screen.getByRole('button', { name: 'Approve' }))
    await waitFor(() => expect(approveDeviceMock).toHaveBeenCalledWith('ABCD-EFGH'))
  })

  it('an unknown code is an inline error and never offers Approve', async () => {
    const user = userEvent.setup()
    lookupDeviceMock.mockRejectedValue(new Error('invalid or expired user_code'))
    renderWithProviders(<OAuthDevicePage />, { route: '/device', path: '/device' })

    await user.type(screen.getByLabelText('User code'), 'ZZZZ-ZZZZ{Enter}')

    expect(await screen.findByRole('alert')).toHaveTextContent('invalid or expired user_code')
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument()
  })
})

describe('OAuthCIBAPage', () => {
  it('shows the binding message from the server, not the URL', async () => {
    lookupCIBAMock.mockResolvedValue({ client_name: 'Shop', client_id: 'shop', scopes: ['openid'], binding_message: 'Pay 42 EUR', expires_at: 0 })
    renderWithProviders(<OAuthCIBAPage />, { route: '/ciba?auth_req_id=r1&binding_message=Claim%20your%20prize', path: '/ciba' })

    expect(await screen.findByText('Pay 42 EUR')).toBeInTheDocument()
    expect(screen.queryByText(/Claim your prize/)).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Approve' })).toBeEnabled()
    expect(lookupCIBAMock).toHaveBeenCalledWith('r1')
  })
})
