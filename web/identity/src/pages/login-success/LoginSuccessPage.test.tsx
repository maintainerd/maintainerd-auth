/**
 * UIX-118: the one continuation point after a sign-in. It resumes the pending
 * authorize request by its request_id and always leaves the page.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { Route, Routes } from 'react-router-dom'
import { renderWithProviders } from '@/test/utils'
import { ApiError } from '@/services/api/client'
import LoginSuccessPage from './LoginSuccessPage'

const { continueMock } = vi.hoisted(() => ({ continueMock: vi.fn() }))
vi.mock('@/hooks/useTenant', () => ({ useTenant: () => ({ currentTenant: null }) }))
vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return { ...actual, continueOAuth: continueMock }
})

const originalLocation = window.location
let assignMock: ReturnType<typeof vi.fn>

function open(search: string) {
  assignMock = vi.fn()
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { ...originalLocation, pathname: '/login-success', search, assign: assignMock },
  })
  return renderWithProviders(
    <Routes>
      <Route path="/login-success" element={<LoginSuccessPage />} />
      <Route path="/account/profile" element={<h1>Account profile</h1>} />
      <Route path="/oauth/consent/:id" element={<h1>Consent page</h1>} />
    </Routes>,
    { route: `/login-success${search}`, path: '/*' },
  )
}

describe('LoginSuccessPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
  })
  afterEach(() => Object.defineProperty(window, 'location', { configurable: true, value: originalLocation }))

  it('resumes the authorize request and sends the browser to the client', async () => {
    continueMock.mockResolvedValue({ redirect_uri: 'https://app.example.com/cb?code=c&state=s' })
    open('?request_id=r1')

    await vi.waitFor(() => expect(assignMock).toHaveBeenCalledWith('https://app.example.com/cb?code=c&state=s'))
    expect(continueMock).toHaveBeenCalledWith('r1')
    expect(screen.queryByRole('heading', { name: 'Account profile' })).not.toBeInTheDocument()
  })

  it('hands over to the consent page when the client needs consent', async () => {
    continueMock.mockResolvedValue({ consent_challenge: 'ch 1' })
    open('?request_id=r1')
    expect(await screen.findByRole('heading', { name: 'Consent page' })).toBeInTheDocument()
  })

  it('lands on the account when the authorize request can no longer be resumed', async () => {
    continueMock.mockRejectedValue(new ApiError({ message: 'expired', status: 400 }))
    open('?request_id=gone')

    expect(await screen.findByRole('heading', { name: 'Account profile' })).toBeInTheDocument()
    expect(assignMock).not.toHaveBeenCalled()
  })

  it('is a direct sign-in without a request_id: straight to the account', async () => {
    open('')
    expect(await screen.findByRole('heading', { name: 'Account profile' })).toBeInTheDocument()
    expect(continueMock).not.toHaveBeenCalled()
  })
})
