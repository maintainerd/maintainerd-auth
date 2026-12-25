import { describe, expect, it, vi, beforeEach } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { ApiError } from '@/services/api/errors'
import CancelDeletionPage from './CancelDeletionPage'
import DeletionScheduledPage from './DeletionScheduledPage'

const { cancelMock } = vi.hoisted(() => ({ cancelMock: vi.fn() }))

vi.mock('@/services/api/account', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/account')>('@/services/api/account')
  return { ...actual, cancelAccountDeletion: cancelMock }
})

vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({ currentTenant: null }),
}))

const path = '/account/deletion/cancel'

describe('CancelDeletionPage', () => {
  beforeEach(() => vi.clearAllMocks())

  it('waits for a click before spending the token', async () => {
    const user = userEvent.setup()
    cancelMock.mockResolvedValueOnce(undefined)
    renderWithProviders(<CancelDeletionPage />, { route: `${path}?token=abc`, path })

    expect(cancelMock).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: 'Cancel the deletion' }))

    expect(await screen.findByText('Your account is restored')).toBeInTheDocument()
    expect(cancelMock).toHaveBeenCalledWith('abc')
  })

  it('shows one generic message for an invalid, used or expired link', async () => {
    const user = userEvent.setup()
    cancelMock.mockRejectedValueOnce(new ApiError({ message: 'This cancellation link is invalid or has expired', status: 400 }))
    renderWithProviders(<CancelDeletionPage />, { route: `${path}?token=used`, path })

    await user.click(screen.getByRole('button', { name: 'Cancel the deletion' }))

    expect(await screen.findByText('This link cannot be used')).toBeInTheDocument()
  })

  it('rejects a link without a token without calling the API', () => {
    renderWithProviders(<CancelDeletionPage />, { route: path, path })
    expect(screen.getByText('This link cannot be used')).toBeInTheDocument()
    expect(cancelMock).not.toHaveBeenCalled()
  })
})

describe('DeletionScheduledPage', () => {
  const scheduled = '/account/deletion/scheduled'

  it('explains the email and the signed-out state', () => {
    renderWithProviders(<DeletionScheduledPage />, { route: `${scheduled}?on=2026-12-19T10:00:00Z`, path: scheduled })
    expect(screen.getByText('Your account is scheduled for deletion')).toBeInTheDocument()
    expect(screen.getByText(/signed out.*emailed you a link to cancel/)).toBeInTheDocument()
  })

  it('keeps the generic copy when the date is missing or malformed', () => {
    renderWithProviders(<DeletionScheduledPage />, { route: `${scheduled}?on=not-a-date`, path: scheduled })
    expect(screen.getByText('Your account is scheduled for deletion')).toBeInTheDocument()
    expect(screen.queryByText(/Invalid Date|not-a-date/)).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Back to sign in' })).toHaveAttribute('href', '/login')
  })

  it('says the account is gone after an immediate erasure', () => {
    renderWithProviders(<DeletionScheduledPage />, { route: `${scheduled}?erased=1`, path: scheduled })
    expect(screen.getByText('Your account was deleted')).toBeInTheDocument()
  })

  it('a double click on the cancel button spends the token once (UIX-306)', async () => {
    const user = userEvent.setup()
    cancelMock.mockReturnValue(new Promise(() => {}))
    renderWithProviders(<CancelDeletionPage />, { route: `${path}?token=abc`, path })

    await user.dblClick(screen.getByRole('button', { name: 'Cancel the deletion' }))

    expect(cancelMock).toHaveBeenCalledTimes(1)
  })
})
