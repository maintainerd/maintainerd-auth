/**
 * UIX-106: detours keep the relying party's sign-in (client_id, request_id,
 * return_to, login_hint) and drop everything else on the URL.
 */
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { flowSearch } from './flowContext'
import ForgotPasswordForm from '@/pages/forgot-password/components/ForgotPasswordForm'

const { forgotPasswordMock } = vi.hoisted(() => ({ forgotPasswordMock: vi.fn() }))
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => ({ forgotPassword: forgotPasswordMock }) }))

describe('flowSearch', () => {
  it('keeps the flow keys and drops tokens and signatures', () => {
    expect(flowSearch('?client_id=app&request_id=r1&token=secret&sig=s&expires=1&return_to=%2Foauth%2Fauthorize&login_hint=a%40b.c'))
      .toBe('client_id=app&request_id=r1&return_to=%2Foauth%2Fauthorize&login_hint=a%40b.c')
  })
})

describe('ForgotPasswordForm', () => {
  beforeEach(() => vi.clearAllMocks())

  it('sends the pending request_id and keeps the flow on the way back', async () => {
    const user = userEvent.setup()
    forgotPasswordMock.mockResolvedValue(undefined)
    renderWithProviders(<ForgotPasswordForm />, { route: '/forgot-password?client_id=app&request_id=r1', path: '/forgot-password' })

    expect(screen.getAllByRole('link', { name: /back to login|sign in/i })[0]).toHaveAttribute('href', '/login?client_id=app&request_id=r1')
    await user.type(screen.getByRole('textbox', { name: /email/i }), 'u@example.com{Enter}')

    await waitFor(() => expect(forgotPasswordMock).toHaveBeenCalledWith('u@example.com', 'r1'))
  })
})
