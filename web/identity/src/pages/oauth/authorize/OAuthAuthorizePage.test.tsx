/**
 * UIX-103: login_required over a live session (max_age) must show the login
 * form, not loop; step_up_required runs the second factor in place and retries
 * once on the elevated session cookie.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import { renderWithProviders } from '@/test/utils'
import { ApiError } from '@/services/api/client'
import OAuthAuthorizePage from './OAuthAuthorizePage'

const { authorizeMock, requestStepUpMock, navigateMock, authState } = vi.hoisted(() => ({
  authorizeMock: vi.fn(),
  requestStepUpMock: vi.fn(),
  navigateMock: vi.fn(),
  authState: { isAuthenticated: true },
}))

vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return { ...actual, authorizeOAuth: authorizeMock }
})
vi.mock('@/services/api/stepUp', () => ({ requestStepUp: requestStepUpMock }))
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => authState }))
vi.mock('@/hooks/useTenant', () => ({
  useTenant: () => ({ currentTenant: null, defaultClient: { client_id: 'identity' }, isLoading: false }),
}))
vi.mock('react-router-dom', async () => {
  const actual = await vi.importActual<typeof import('react-router-dom')>('react-router-dom')
  return { ...actual, useNavigate: () => navigateMock }
})

const QUERY = 'client_id=app&response_type=code&redirect_uri=https%3A%2F%2Fapp.example%2Fcb&state=s&max_age=0'
const originalLocation = window.location
let assignMock: ReturnType<typeof vi.fn>

function oauthError(code: string, status: number, requestId?: string) {
  return new ApiError({ message: 'server sentence', code, status, requestId })
}

beforeEach(() => {
  vi.clearAllMocks()
  sessionStorage.clear()
  authState.isAuthenticated = true
  assignMock = vi.fn()
  Object.defineProperty(window, 'location', {
    configurable: true,
    value: { origin: originalLocation.origin, pathname: '/oauth/authorize', search: `?${QUERY}`, assign: assignMock },
  })
})

afterEach(() => {
  Object.defineProperty(window, 'location', { configurable: true, value: originalLocation })
})

function renderPage() {
  return renderWithProviders(<OAuthAuthorizePage />, { route: `/oauth/authorize?${QUERY}`, path: '/oauth/authorize' })
}

describe('OAuthAuthorizePage (UIX-103)', () => {
  it('login_required over a live session forces the login form with the request_id', async () => {
    authorizeMock.mockRejectedValue(oauthError('login_required', 401, 'req-1'))
    renderPage()

    await waitFor(() => expect(navigateMock).toHaveBeenCalled())
    const target = new URL(navigateMock.mock.calls[0][0], 'http://x')
    expect(target.pathname).toBe('/login')
    expect(target.searchParams.get('prompt')).toBe('login')
    expect(target.searchParams.get('request_id')).toBe('req-1')
  })

  it('login_required without a session does not force prompt=login', async () => {
    authState.isAuthenticated = false
    authorizeMock.mockRejectedValue(oauthError('login_required', 401, 'req-1'))
    renderPage()

    await waitFor(() => expect(navigateMock).toHaveBeenCalled())
    const target = new URL(navigateMock.mock.calls[0][0], 'http://x')
    expect(target.searchParams.get('prompt')).toBeNull()
  })

  it("a pushed request's ui_locales, returned with login_required, reaches the login URL (UIX-117)", async () => {
    authState.isAuthenticated = false
    authorizeMock.mockRejectedValue(new ApiError({ message: 'm', code: 'login_required', status: 401, requestId: 'req-1', uiLocales: 'fr-CA fr' }))
    renderPage()

    await waitFor(() => expect(navigateMock).toHaveBeenCalled())
    const target = new URL(navigateMock.mock.calls[0][0], 'http://x')
    expect(target.pathname).toBe('/login')
    expect(target.searchParams.get('ui_locales')).toBe('fr-CA fr')
  })

  it('step_up_required runs the step-up and retries once on the elevated session cookie', async () => {
    authorizeMock
      .mockRejectedValueOnce(oauthError('step_up_required', 403))
      .mockResolvedValueOnce({ redirect_uri: 'https://app.example/cb?code=c&state=s' })
    requestStepUpMock.mockResolvedValue(undefined)
    renderPage()

    await waitFor(() => expect(assignMock).toHaveBeenCalledWith('https://app.example/cb?code=c&state=s'))
    expect(authorizeMock).toHaveBeenCalledTimes(2)
    // No token is handed to the retry: the cookie carries it (UIX-114).
    expect(authorizeMock.mock.calls[1]).toHaveLength(1)
  })

  it('a cancelled step-up offers enrolment instead of a raw error code', async () => {
    authorizeMock.mockRejectedValue(oauthError('step_up_required', 403))
    requestStepUpMock.mockRejectedValue(new Error('cancelled'))
    renderPage()

    expect(await screen.findByRole('heading', { name: 'Two-step verification required' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Set up two-step verification' })).toBeInTheDocument()
    expect(screen.queryByText('step_up_required')).not.toBeInTheDocument()
  })
})
