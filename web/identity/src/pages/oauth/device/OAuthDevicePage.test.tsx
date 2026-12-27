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

const { lookupDeviceMock, approveDeviceMock, lookupCIBAMock, decideCIBAMock } = vi.hoisted(() => ({
  lookupDeviceMock: vi.fn(),
  approveDeviceMock: vi.fn(),
  lookupCIBAMock: vi.fn(),
  decideCIBAMock: vi.fn(),
}))

vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return {
    ...actual,
    lookupOAuthDevice: lookupDeviceMock,
    approveOAuthDevice: approveDeviceMock,
    lookupOAuthCIBA: lookupCIBAMock,
    approveOAuthCIBA: decideCIBAMock,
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

  it('an unknown, expired or malformed code shows the page\'s own copy, never the server\'s protocol phrase (UIX-319)', async () => {
    const user = userEvent.setup()
    renderWithProviders(<OAuthDevicePage />, { route: '/device', path: '/device' })
    const copy = 'This code is not valid or has expired. Check the code on your device.'

    for (const [status, message, code] of [
      [400, 'invalid or expired user_code', 'ZZZZ-ZZZZ'],
      [400, 'Validation failed', 'A'],
      [404, 'not found', 'QQQQ-QQQQ'],
    ] as const) {
      lookupDeviceMock.mockRejectedValueOnce(Object.assign(new Error(message), { status }))
      await user.clear(screen.getByLabelText('User code'))
      await user.type(screen.getByLabelText('User code'), `${code}{Enter}`)
      expect(await screen.findByRole('alert')).toHaveTextContent(copy)
      expect(screen.queryByText(message)).not.toBeInTheDocument()
      expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument()
    }
  })

  it('keeps the server\'s own message for a throttle or an outage', async () => {
    const user = userEvent.setup()
    lookupDeviceMock.mockRejectedValue(Object.assign(new Error('Too many attempts. Try again in 30 seconds.'), { status: 429 }))
    renderWithProviders(<OAuthDevicePage />, { route: '/device', path: '/device' })

    await user.type(screen.getByLabelText('User code'), 'ZZZZ-ZZZZ{Enter}')

    expect(await screen.findByRole('alert')).toHaveTextContent('Too many attempts. Try again in 30 seconds.')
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

  it('a request that cannot be answered says so in plain words and offers no decision (UIX-357)', async () => {
    const answered = /not for you, has expired, or was already answered/
    lookupCIBAMock.mockRejectedValueOnce(Object.assign(new Error('auth_req_id not found'), { status: 400 }))
    renderWithProviders(<OAuthCIBAPage />, { route: '/ciba?auth_req_id=r1', path: '/ciba' })
    expect(await screen.findByRole('alert')).toHaveTextContent(answered)
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument()
  })

  it('an answer that comes too late, or meets an outage, is explained too', async () => {
    const user = userEvent.setup()
    lookupCIBAMock.mockResolvedValue({ client_id: 'shop', scopes: ['openid'], expires_at: 0 })
    decideCIBAMock.mockRejectedValueOnce(Object.assign(new Error('auth_req_id has expired'), { status: 400 }))
    decideCIBAMock.mockRejectedValueOnce(Object.assign(new Error('Try again later.'), { status: 503 }))
    renderWithProviders(<OAuthCIBAPage />, { route: '/ciba?auth_req_id=r1', path: '/ciba' })
    await user.click(await screen.findByRole('button', { name: 'Approve' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(/already answered/)
    await user.click(screen.getByRole('button', { name: 'Approve' }))
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Try again later.'))
  })
})
