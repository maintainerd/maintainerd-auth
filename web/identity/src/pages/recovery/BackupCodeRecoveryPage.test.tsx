import { describe, expect, it, vi, beforeEach } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/utils'
import BackupCodeRecoveryPage from './BackupCodeRecoveryPage'

const { postMock, refreshAccountMock, navigateMock } = vi.hoisted(() => ({
  postMock: vi.fn(),
  refreshAccountMock: vi.fn(),
  navigateMock: vi.fn(),
}))

vi.mock('@/services/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/client')>('@/services/api/client')
  return { ...actual, post: postMock }
})

vi.mock('@/hooks/useAuth', () => ({
  useAuth: () => ({ refreshAccount: refreshAccountMock }),
}))

vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({ currentTenant: null }),
}))

vi.mock('react-router-dom', async () => {
  const actual = await vi.importActual<typeof import('react-router-dom')>('react-router-dom')
  return { ...actual, useNavigate: () => navigateMock }
})

const RECOVERY_ROUTE = '/recovery?client_id=identity-client&provider_id=maintainerd'

async function fillAndSubmit(user: ReturnType<typeof userEvent.setup>, code = 'ABCD-1234') {
  await user.type(screen.getByLabelText('Email address'), 'ada@example.com')
  await user.type(screen.getByLabelText(/^Password/), 'S3cret-pass!')
  await user.type(screen.getByLabelText('Backup code'), code)
  await user.click(screen.getByRole('button', { name: 'Recover Account' }))
}

function renderPage(route = RECOVERY_ROUTE) {
  return renderWithProviders(<BackupCodeRecoveryPage />, { route, path: '/recovery' })
}

describe('BackupCodeRecoveryPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    postMock.mockResolvedValue({ success: true })
    refreshAccountMock.mockResolvedValue({
      user_id: 'user-1',
      email: 'ada@example.com',
      email_verified: true,
      profiles: [{ profile_id: 'p1', first_name: 'Ada', display_name: 'Ada', default: true }],
    })
  })

  // user.VerifyBackupCodeDTO: email, password (first factor), code, client_id;
  // provider_id only when the link carries one. Cookie delivery (UIX-102).
  it('sends the fields the endpoint validates with cookie delivery', async () => {
    const user = userEvent.setup()
    renderPage()

    await fillAndSubmit(user)

    await waitFor(() => expect(postMock).toHaveBeenCalledTimes(1))
    expect(postMock).toHaveBeenCalledWith('/recovery/backup-code', {
      email: 'ada@example.com',
      password: 'S3cret-pass!',
      code: 'ABCD-1234',
      client_id: 'identity-client',
      provider_id: 'maintainerd',
    }, { headers: { 'X-Token-Delivery': 'cookie' } })
    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith('/login-success', { replace: true }))
  })

  // UIX-102: the lockout page's plain link has no provider; client_id is enough,
  // and the pending authorize request is resumed.
  it('works without a provider and continues the authorize request', async () => {
    const user = userEvent.setup()
    renderPage('/recovery?client_id=identity-client&request_id=req-1')

    await fillAndSubmit(user)

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith('/login-success?request_id=req-1', { replace: true }))
    expect(postMock.mock.calls[0][1]).not.toHaveProperty('provider_id')
  })

  it('prefills the email the recovery link addressed', async () => {
    renderPage(`${RECOVERY_ROUTE}&email=ada%40example.com`)

    expect(screen.getByLabelText('Email address')).toHaveValue('ada@example.com')
  })

  it('asks for an email address instead of submitting an unusable request', async () => {
    const user = userEvent.setup()
    renderPage()

    await user.type(screen.getByLabelText(/^Password/), 'S3cret-pass!')
    await user.type(screen.getByLabelText('Backup code'), 'ABCD-1234')
    await user.click(screen.getByRole('button', { name: 'Recover Account' }))

    expect(await screen.findByText('Enter the email address on your account.')).toBeInTheDocument()
    expect(postMock).not.toHaveBeenCalled()
  })

  it('clears the email error on the next keystroke, not on revalidation', async () => {
    const user = userEvent.setup()
    renderPage()

    await user.type(screen.getByLabelText(/^Password/), 'S3cret-pass!')
    await user.type(screen.getByLabelText('Backup code'), 'ABCD-1234')
    await user.click(screen.getByRole('button', { name: 'Recover Account' }))
    expect(await screen.findByText('Enter the email address on your account.')).toBeInTheDocument()

    await user.type(screen.getByLabelText('Email address'), 'a')
    expect(screen.queryByText('Enter the email address on your account.')).not.toBeInTheDocument()
    expect(postMock).not.toHaveBeenCalled()
  })

  // Without a client the request cannot pass validation, and a backup code is
  // single-use — burning one on a request guaranteed to 400 is not acceptable.
  it('blocks up front when no client is known', () => {
    renderPage('/recovery')

    expect(screen.getByText('This recovery link is incomplete')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Recover Account' })).not.toBeInTheDocument()
  })

  // The code is spent; if the browser still has no session, say so honestly.
  it('does not claim a sign-in when no session was established', async () => {
    const user = userEvent.setup()
    refreshAccountMock.mockResolvedValue(null)
    renderPage()

    await fillAndSubmit(user)

    expect(await screen.findByText('Backup code accepted')).toBeInTheDocument()
    expect(screen.getByText(/could not sign you in on this device/i)).toBeInTheDocument()
    expect(navigateMock).not.toHaveBeenCalled()
  })

  it('surfaces a rejected code inline instead of routing away', async () => {
    const user = userEvent.setup()
    postMock.mockRejectedValueOnce(new Error('invalid email, password, or backup code'))
    renderPage()

    await fillAndSubmit(user, 'WRONG-CODE')

    expect(await screen.findByRole('alert')).toHaveTextContent('invalid email, password, or backup code')
    expect(navigateMock).not.toHaveBeenCalled()
  })
})
