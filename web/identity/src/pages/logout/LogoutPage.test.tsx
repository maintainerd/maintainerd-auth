/**
 * UIX-105: RP-initiated logout always ends on this branded page: signed out,
 * or (with ?error) told the sign-out was refused, never raw JSON.
 */
import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/utils'
import LogoutPage from './LogoutPage'

vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))
vi.mock('@/hooks/useLoginPageCopy', () => ({ useLoginPageCopy: () => ({ title: "You've been signed out", subtitle: 'See you soon.' }) }))

describe('LogoutPage', () => {
  it('confirms the sign-out', () => {
    renderWithProviders(<LogoutPage />, { route: '/logout?client_id=app', path: '/logout' })
    expect(screen.getByRole('heading', { name: "You've been signed out" })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Sign in again' })).toBeInTheDocument()
  })

  it('explains a refused sign-out without printing the code', () => {
    renderWithProviders(<LogoutPage />, { route: '/logout?error=invalid_request', path: '/logout' })
    expect(screen.getByRole('heading', { name: 'Sign-out could not be completed' })).toBeInTheDocument()
    expect(screen.queryByText(/invalid_request/)).not.toBeInTheDocument()
  })

  it('does not claim the session is still live when the server failed (UIX-252)', () => {
    renderWithProviders(<LogoutPage />, { route: '/logout?error=server_error', path: '/logout' })
    expect(screen.getByRole('heading', { name: 'Sign-out could not be completed' })).toBeInTheDocument()
    expect(screen.getByText(/you may still be signed in here/)).toBeInTheDocument()
  })
})
