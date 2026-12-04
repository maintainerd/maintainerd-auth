/**
 * UIX-118: RP-initiated logout. With an id_token_hint it signs out at once;
 * without one the user confirms first (RP-Initiated Logout 1.0 §2).
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import OAuthEndSessionPage from './OAuthEndSessionPage'

vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))

const originalLocation = window.location
let assignMock: ReturnType<typeof vi.fn>

function at(search: string) {
  assignMock = vi.fn()
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { origin: originalLocation.origin, pathname: '/oauth/end_session', search, assign: assignMock },
  })
}

beforeEach(() => vi.clearAllMocks())
afterEach(() => Object.defineProperty(window, 'location', { configurable: true, value: originalLocation }))

describe('OAuthEndSessionPage', () => {
  it('signs out straight away with an id_token_hint', () => {
    at('?id_token_hint=h&post_logout_redirect_uri=https%3A%2F%2Fapp.example%2Fbye')
    renderWithProviders(<OAuthEndSessionPage />, { route: '/oauth/end_session', path: '/oauth/end_session' })
    expect(assignMock).toHaveBeenCalledWith(expect.stringContaining('/oauth/end_session?id_token_hint=h'))
  })

  it('asks first without a hint, and signs out only on confirmation', async () => {
    const user = userEvent.setup()
    at('?client_id=app')
    renderWithProviders(<OAuthEndSessionPage />, { route: '/oauth/end_session', path: '/oauth/end_session' })

    expect(screen.getByRole('heading', { name: 'Sign out?' })).toBeInTheDocument()
    expect(assignMock).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Sign out' }))
    expect(assignMock).toHaveBeenCalledWith(expect.stringContaining('/oauth/end_session?client_id=app'))
  })
})
