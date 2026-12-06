/**
 * UIX-118: confirming a federated identity against an existing account. The
 * upstream identity is read over a browser-bound call (IDP-003), confirmed,
 * then the broker session resumes back to the app.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { ApiError } from '@/services/api/errors'
import AccountLinkPage from './AccountLinkPage'

const { fetchLinkMock, confirmMock, resumeMock, auth } = vi.hoisted(() => ({
  fetchLinkMock: vi.fn(),
  confirmMock: vi.fn(),
  resumeMock: vi.fn(),
  auth: { account: { user_id: 'u1' } as object | null },
}))

vi.mock('@/services/api/auth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/auth')>('@/services/api/auth')
  return { ...actual, fetchAccountLink: fetchLinkMock, confirmAccountLink: confirmMock, resumeBrokerSession: resumeMock }
})
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => auth }))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))

const path = '/account-link'
const originalLocation = window.location
let location: { href: string; pathname: string; search: string }

function open(search: string) {
  location = { href: `https://id.test${path}${search}`, pathname: path, search }
  Object.defineProperty(window, 'location', { configurable: true, value: location })
  return renderWithProviders(<AccountLinkPage />, { route: `${path}${search}`, path })
}

describe('AccountLinkPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    auth.account = { user_id: 'u1' }
    fetchLinkMock.mockResolvedValue({ provider: 'google', email: 'ada@example.com', display_name: 'Ada' })
  })
  afterEach(() => {
    vi.useRealTimers()
    Object.defineProperty(window, 'location', { configurable: true, value: originalLocation })
  })

  it('links the accounts and resumes the broker session back to the app', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    confirmMock.mockResolvedValue({ provider: 'google', status: 'linked' })
    resumeMock.mockResolvedValue({ redirect_url: 'https://app.example.com/cb?code=c' })
    open('?token=tok&broker_session=bs')

    expect(await screen.findByRole('heading', { name: 'Link your Google account' })).toBeInTheDocument()
    expect(screen.getByText('ada@example.com')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Link Google account' }))

    expect(await screen.findByText('Accounts linked')).toBeInTheDocument()
    expect(fetchLinkMock).toHaveBeenCalledWith('tok')
    expect(confirmMock).toHaveBeenCalledWith('tok')
    expect(resumeMock).toHaveBeenCalledWith({ broker_session_id: 'bs', account_link_token: 'tok' })
    await vi.advanceTimersByTimeAsync(1500)
    expect(location.href).toBe('https://app.example.com/cb?code=c')
  })

  it('shows a failed confirmation inline and stays on the page', async () => {
    const user = userEvent.setup()
    confirmMock.mockRejectedValue(new ApiError({ message: 'This link was already used', status: 400 }))
    open('?token=tok&broker_session=bs')

    await user.click(await screen.findByRole('button', { name: 'Link Google account' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('This link was already used')
    expect(resumeMock).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: 'Link Google account' })).toBeEnabled()
  })

  it('refuses a link opened in another browser (the bound lookup fails)', async () => {
    fetchLinkMock.mockRejectedValue(new ApiError({ message: 'not found', status: 404 }))
    open('?token=tok&broker_session=bs')

    expect(await screen.findByText('Invalid link')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Link .* account/ })).not.toBeInTheDocument()
  })

  it('refuses a link without its broker session', () => {
    open('?token=tok')
    expect(screen.getByText('Invalid link')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Link .* account/ })).not.toBeInTheDocument()
    expect(confirmMock).not.toHaveBeenCalled()
  })

  it('asks a signed-out visitor to sign in first, and comes back here after', async () => {
    auth.account = null
    open('?token=tok&broker_session=bs')

    const signIn = await screen.findByRole('link', { name: 'Sign in to continue' })
    expect(signIn).toHaveAttribute('href', `/login?return_to=${encodeURIComponent(`${path}?token=tok&broker_session=bs`)}`)
    expect(screen.queryByRole('button', { name: /Link .* account/ })).not.toBeInTheDocument()
  })
})
