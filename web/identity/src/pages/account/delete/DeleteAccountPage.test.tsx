import { describe, expect, it, vi, beforeEach } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import { ApiError } from '@/services/api/errors'
import DeleteAccountPage from './DeleteAccountPage'

const { deleteAccountMock, navigateMock, logoutMock, auth } = vi.hoisted(() => ({
  deleteAccountMock: vi.fn(),
  navigateMock: vi.fn(),
  logoutMock: vi.fn(),
  auth: { graceDays: 14 as number | undefined },
}))

vi.mock('@/services/api/account', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/account')>('@/services/api/account')
  return { ...actual, deleteAccount: deleteAccountMock }
})

vi.mock('@/hooks/useAuth', () => ({
  useAuth: () => ({ logout: logoutMock, account: { account_deletion_grace_days: auth.graceDays } }),
}))

vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({ currentTenant: null }),
}))

vi.mock('react-router-dom', async () => {
  const actual = await vi.importActual<typeof import('react-router-dom')>('react-router-dom')
  return { ...actual, useNavigate: () => navigateMock }
})

function render() {
  return renderWithProviders(<DeleteAccountPage />, { route: '/account/delete', path: '/account/delete' })
}

async function submitTwice(user: ReturnType<typeof userEvent.setup>, password: string) {
  if (password) await user.type(screen.getByLabelText(/Current password/), password)
  await user.click(screen.getByRole('button', { name: 'Delete my account' }))
  await user.click(await screen.findByRole('button', { name: 'Yes, delete my account' }))
}

describe('DeleteAccountPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    auth.graceDays = 14
    logoutMock.mockResolvedValue(undefined)
  })

  it('states the tenant grace period in the warning', () => {
    auth.graceDays = 7
    render()
    expect(screen.getByText(/erased after 7 days/)).toBeInTheDocument()
    expect(screen.getByText(/cancel\s+with the link we email you/)).toBeInTheDocument()
  })

  it('warns that a grace period of 0 erases at once', () => {
    auth.graceDays = 0
    render()
    expect(screen.getByText(/erased immediately\. This cannot be undone/)).toBeInTheDocument()
  })

  it('asks for confirmation before it deletes anything', async () => {
    const user = userEvent.setup()
    render()
    await user.type(screen.getByLabelText(/Current password/), 'Password123!')
    await user.click(screen.getByRole('button', { name: 'Delete my account' }))
    expect(screen.getByText(/Are you sure\?/)).toBeInTheDocument()
    expect(deleteAccountMock).not.toHaveBeenCalled()
  })

  it('puts a wrong password on the field', async () => {
    const user = userEvent.setup()
    deleteAccountMock.mockRejectedValueOnce(new ApiError({ message: 'invalid current password', status: 401 }))
    render()
    await submitTwice(user, 'wrong')
    expect(await screen.findByText('Current password is incorrect.')).toBeInTheDocument()
    expect(navigateMock).not.toHaveBeenCalled()
  })

  it('offers a fresh sign-in to a password-less account whose sign-in is stale', async () => {
    const user = userEvent.setup()
    deleteAccountMock.mockRejectedValueOnce(
      new ApiError({ message: 'Sign in again to continue', status: 403, code: 'reauthentication_required' }),
    )
    render()
    await submitTwice(user, '')
    expect(deleteAccountMock).toHaveBeenCalledWith('')
    expect(await screen.findByRole('button', { name: 'Sign in again' })).toBeInTheDocument()
  })

  // UIX-115: the fresh sign-in comes back here instead of the account home.
  it('sends a stale sign-in to sign in again and back to this page', async () => {
    const user = userEvent.setup()
    deleteAccountMock.mockRejectedValueOnce(
      new ApiError({ message: 'Sign in again to continue', status: 403, code: 'reauthentication_required' }),
    )
    render()
    await submitTwice(user, '')
    await user.click(await screen.findByRole('button', { name: 'Sign in again' }))
    await vi.waitFor(() => expect(navigateMock).toHaveBeenCalled())
    expect(logoutMock).toHaveBeenCalled()
    expect(navigateMock).toHaveBeenCalledWith('/login?return_to=%2Faccount%2Fdelete', { replace: true })
  })

  it('signs out and shows the scheduled state after the request', async () => {
    const user = userEvent.setup()
    deleteAccountMock.mockResolvedValueOnce({ scheduled_for: '2026-12-19T10:00:00Z', erased: false })
    render()
    await submitTwice(user, 'Password123!')
    await vi.waitFor(() => expect(navigateMock).toHaveBeenCalled())
    expect(deleteAccountMock).toHaveBeenCalledWith('Password123!')
    expect(logoutMock).toHaveBeenCalled()
    expect(navigateMock).toHaveBeenCalledWith(
      '/account/deletion/scheduled?on=2026-12-19T10%3A00%3A00Z',
      { replace: true, flushSync: true },
    )
  })

  // UIX-309: dropping the local session while this page is still mounted lets the
  // route guard send the person to /login over the confirmation.
  it('lands on the confirmation before it drops the local session', async () => {
    const user = userEvent.setup()
    deleteAccountMock.mockResolvedValueOnce({ scheduled_for: '2026-12-19T10:00:00Z', erased: false })
    render()
    await submitTwice(user, 'Password123!')
    await vi.waitFor(() => expect(logoutMock).toHaveBeenCalled())
    expect(navigateMock.mock.invocationCallOrder[0]).toBeLessThan(logoutMock.mock.invocationCallOrder[0])
  })

  it('still lands on the confirmation when /logout refuses because the session is already revoked', async () => {
    const user = userEvent.setup()
    logoutMock.mockRejectedValueOnce(new ApiError({ message: 'unauthorized', status: 401 }))
    deleteAccountMock.mockResolvedValueOnce({ scheduled_for: '2026-12-19T10:00:00Z', erased: true })
    render()
    await submitTwice(user, 'Password123!')
    await vi.waitFor(() => expect(logoutMock).toHaveBeenCalled())
    expect(navigateMock).toHaveBeenCalledWith('/account/deletion/scheduled?on=2026-12-19T10%3A00%3A00Z&erased=1', { replace: true, flushSync: true })
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('a double click on the confirmation sends one request (UIX-306)', async () => {
    const user = userEvent.setup()
    deleteAccountMock.mockReturnValue(new Promise(() => {}))
    render()
    await user.type(screen.getByLabelText(/Current password/), 'Password123!')
    await user.click(screen.getByRole('button', { name: 'Delete my account' }))
    await user.dblClick(await screen.findByRole('button', { name: 'Yes, delete my account' }))
    expect(deleteAccountMock).toHaveBeenCalledTimes(1)
  })
})
