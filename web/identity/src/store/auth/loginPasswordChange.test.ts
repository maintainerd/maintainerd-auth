/**
 * AUN-022: a forced password change used to be a dead end — the thunk treated
 * the session-less 200 as success and fetched an account that does not exist.
 */
import { describe, expect, it, vi } from 'vitest'

const { loginMock, verifyMFALoginMock, fetchAccountMock } = vi.hoisted(() => ({
  loginMock: vi.fn(),
  verifyMFALoginMock: vi.fn(),
  fetchAccountMock: vi.fn(),
}))

vi.mock('@/services', async () => {
  const actual = await vi.importActual<typeof import('@/services')>('@/services')
  return { ...actual, login: loginMock, verifyMFALogin: verifyMFALoginMock, fetchAccount: fetchAccountMock }
})

import { completeMFALoginAsync, loginAsync } from './actions'

describe('loginAsync forced password change', () => {
  it('returns the reset ticket instead of fetching the account', async () => {
    const params = { client_id: 'c1', token: 't', expires: '1', sig: 's' }
    loginMock.mockResolvedValue({
      success: true,
      message: 'Password change required',
      data: { require_password_change: true, password_change_params: params },
    })

    const action = await loginAsync({ username: 'u', password: 'p' })(vi.fn(), () => ({}), undefined)

    expect(fetchAccountMock).not.toHaveBeenCalled()
    expect(action.payload).toMatchObject({ data: null, passwordChangeRequired: true, passwordChangeParams: params })
  })
})

describe('completeMFALoginAsync forced password change', () => {
  it('returns the reset ticket after MFA instead of fetching the account', async () => {
    const params = { client_id: 'c1', token: 't', expires: '1', sig: 's' }
    verifyMFALoginMock.mockResolvedValue({
      success: true,
      message: 'Password change required',
      data: { require_password_change: true, password_change_params: params },
    })

    const action = await completeMFALoginAsync({ mfa_challenge_token: 'c', method: 'totp', code: '123456' })(vi.fn(), () => ({}), undefined)

    expect(fetchAccountMock).not.toHaveBeenCalled()
    expect(action.payload).toMatchObject({ data: null, passwordChangeRequired: true, passwordChangeParams: params })
  })
})
