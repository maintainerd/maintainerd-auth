/**
 * UIX-109: consent shows who asks, where the user goes back to, which account
 * signs in and what each permission means; a failed submit on the single-use
 * challenge is inline and cannot be resubmitted.
 */
import { describe, expect, it, vi, beforeEach } from 'vitest'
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
  scopes: ['openid', 'email', 'offline_access', 'photos:read'],
  redirect_uri: 'https://print.example.com/cb',
  expires_at: 0,
}

describe('OAuthConsentPage', () => {
  beforeEach(() => vi.clearAllMocks())

  it('shows the client, destination, account and described permissions', async () => {
    fetchMock.mockResolvedValue(challenge)
    renderWithProviders(<OAuthConsentPage />, { route: '/oauth/consent/c1', path: '/oauth/consent/:challengeId' })

    expect(await screen.findByRole('heading', { name: 'Photo Printer' })).toBeInTheDocument()
    expect(screen.getByText('print.example.com')).toBeInTheDocument()
    expect(screen.getByText('ada@example.com')).toBeInTheDocument()
    expect(screen.getByText('See your email address')).toBeInTheDocument()
    expect(screen.getByText(/Stay signed in/)).toBeInTheDocument()
    expect(screen.getByText('photos:read')).toBeInTheDocument()
  })

  it("shows the client's logo, website, privacy and terms links when it has them", async () => {
    fetchMock.mockResolvedValue({
      ...challenge,
      client_logo_url: 'https://print.example.com/logo.png',
      client_uri: 'https://print.example.com',
      policy_uri: 'https://print.example.com/privacy',
      tos_uri: 'javascript:alert(1)',
    })
    renderWithProviders(<OAuthConsentPage />, { route: '/oauth/consent/c1', path: '/oauth/consent/:challengeId' })

    expect(await screen.findByRole('img', { name: 'Photo Printer logo' })).toHaveAttribute('src', 'https://print.example.com/logo.png')
    expect(screen.getByRole('link', { name: 'Website' })).toHaveAttribute('href', 'https://print.example.com')
    expect(screen.getByRole('link', { name: 'Privacy policy' })).toHaveAttribute('href', 'https://print.example.com/privacy')
    expect(screen.getByRole('link', { name: 'Privacy policy' })).toHaveAttribute('rel', 'noopener noreferrer')
    // A non-https link is never rendered.
    expect(screen.queryByRole('link', { name: 'Terms of service' })).not.toBeInTheDocument()
  })

  it('names the API the permissions are for by its display name', async () => {
    fetchMock.mockResolvedValue({ ...challenge, audience: 'https://api.print.example.com', audience_name: 'Print API' })
    renderWithProviders(<OAuthConsentPage />, { route: '/oauth/consent/c1', path: '/oauth/consent/:challengeId' })

    const api = await screen.findByText('Print API')
    expect(api).toHaveAttribute('title', 'https://api.print.example.com')
    expect(api.parentElement).toHaveTextContent('This will allow Photo Printer to use Print API and to:')
  })

  it('a failed submit is inline and the spent challenge cannot be resubmitted', async () => {
    const user = userEvent.setup()
    fetchMock.mockResolvedValue(challenge)
    submitMock.mockRejectedValue(new Error('consent challenge already used'))
    renderWithProviders(<OAuthConsentPage />, { route: '/oauth/consent/c1', path: '/oauth/consent/:challengeId' })

    await user.click(await screen.findByRole('button', { name: 'Allow' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('consent challenge already used')
    expect(screen.getByRole('link', { name: 'Return to print.example.com' })).toHaveAttribute('href', 'https://print.example.com')
    expect(screen.getByRole('button', { name: 'Allow' })).toBeDisabled()
    expect(screen.getByRole('button', { name: /Deny/ })).toBeDisabled()
  })
})
