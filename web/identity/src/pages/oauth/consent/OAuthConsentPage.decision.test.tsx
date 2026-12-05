/**
 * TST-022 case 8: the scopes shown are exactly the challenge's, Deny sends a
 * deny, and a double click on Allow sends one request.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import OAuthConsentPage from './OAuthConsentPage'

const { fetchMock, submitMock } = vi.hoisted(() => ({ fetchMock: vi.fn(), submitMock: vi.fn() }))

vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return { ...actual, fetchOAuthConsentChallenge: fetchMock, submitOAuthConsent: submitMock }
})
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ account: { email: 'ada@example.com' }, logout: vi.fn() }) }))

const challenge = {
  challenge_id: 'c1',
  client_name: 'Photo Printer',
  client_id: 'printer',
  scopes: ['openid', 'photos:read'],
  redirect_uri: 'https://print.example.com/cb',
  expires_at: 0,
}

const open = () => renderWithProviders(<OAuthConsentPage />, { route: '/oauth/consent/c1', path: '/oauth/consent/:challengeId' })

describe('OAuthConsentPage decisions', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    fetchMock.mockResolvedValue(challenge)
  })

  it('renders only the scopes of the challenge', async () => {
    open()
    expect(await screen.findByText(/photos:read/)).toBeInTheDocument()
    expect(screen.queryByText(/offline_access|photos:write|email/)).not.toBeInTheDocument()
  })

  it('Deny sends a deny for this challenge', async () => {
    const user = userEvent.setup()
    submitMock.mockReturnValue(new Promise(() => {}))
    open()
    await user.click(await screen.findByRole('button', { name: /Deny/ }))
    expect(submitMock).toHaveBeenCalledTimes(1)
    expect(submitMock).toHaveBeenCalledWith('c1', false)
  })

  it('a double click on Allow sends one request', async () => {
    const user = userEvent.setup()
    submitMock.mockReturnValue(new Promise(() => {})) // still in flight
    open()
    const allow = await screen.findByRole('button', { name: 'Allow' })
    await user.dblClick(allow)
    expect(submitMock).toHaveBeenCalledTimes(1)
    expect(submitMock).toHaveBeenCalledWith('c1', true)
  })
})
