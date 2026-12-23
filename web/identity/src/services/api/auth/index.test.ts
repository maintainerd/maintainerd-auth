import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, get, post } from '../client'
import { TOKEN_DELIVERY_HEADER } from '../config'
import {
  beginMFALoginWebAuthn,
  fetchAccount,
  fetchRegistrationContext,
  register,
  registerInvite,
  sendEmailVerification,
  sendMagicLink,
  sendMFALoginEmailOtp,
  sendMFALoginSMS,
  sendSMSLoginCode,
  validateAuthentication,
  verifyEmail,
  verifyMagicLink,
  verifyMFALogin,
  verifySMSLogin,
} from './index'

vi.mock('../client', async () => ({
  get: vi.fn(),
  post: vi.fn(),
  // The client re-exports the package's error type, which unwrap throws; the
  // real class without the real client (and its dev-only debug helper).
  ApiError: (await import('@maintainerd/auth-platform/api/ApiError')).ApiError,
}))

describe('verifyMagicLink', () => {
  beforeEach(() => {
    vi.mocked(post).mockReset()
  })

  it('forwards the complete signed query to the verification endpoint', async () => {
    const signedQuery = 'token=opaque&client_id=identity&expires=1234567890&sig=signed-value%3D'
    vi.mocked(post).mockResolvedValue({ success: true })

    await verifyMagicLink(signedQuery)

    expect(post).toHaveBeenCalledWith(
      `/magic-link/verify?${signedQuery}`,
      {},
      { headers: TOKEN_DELIVERY_HEADER },
    )
  })
})

describe('sendMagicLink', () => {
  beforeEach(() => {
    vi.mocked(post).mockReset()
    vi.mocked(post).mockResolvedValue({ success: true })
  })

  it('uses only the public client context', async () => {
    await sendMagicLink('user@example.com', { clientId: 'identity' })

    expect(post).toHaveBeenCalledWith('/magic-link/send?client_id=identity', {
      email: 'user@example.com',
    })
  })

  it('uses tenant context for first-party identity links', async () => {
    await sendMagicLink('user@example.com', { tenantId: 'acme' })

    expect(post).toHaveBeenCalledWith('/magic-link/send?tenant_id=acme', {
      email: 'user@example.com',
    })
  })
})

describe('verifyMFALogin', () => {
  beforeEach(() => {
    vi.mocked(post).mockReset()
  })

  it('preserves client context for a magic-link MFA challenge', async () => {
    vi.mocked(post).mockResolvedValueOnce({ success: true })
    const request = { mfa_challenge_token: 'challenge', method: 'totp', code: '123456' }

    await verifyMFALogin(request, undefined, 'identity-client')

    expect(post).toHaveBeenCalledWith(
      '/login/mfa/verify?client_id=identity-client',
      request,
      { headers: TOKEN_DELIVERY_HEADER },
    )
  })

  it('preserves tenant context for a first-party MFA challenge', async () => {
    vi.mocked(post).mockResolvedValueOnce({ success: true })
    const request = { mfa_challenge_token: 'challenge', method: 'totp', code: '123456' }

    await verifyMFALogin(request, 'acme')

    expect(post).toHaveBeenCalledWith(
      '/login/mfa/verify?tenant_id=acme',
      request,
      { headers: TOKEN_DELIVERY_HEADER },
    )
  })
})

describe('login MFA challenge helpers', () => {
  beforeEach(() => {
    vi.mocked(post).mockReset()
    vi.mocked(post).mockResolvedValue({ success: true, data: { publicKey: {} } })
  })

  it('sends SMS with tenant context', async () => {
    await sendMFALoginSMS('challenge', { tenantId: 'acme' })

    expect(post).toHaveBeenCalledWith('/login/mfa/send-sms?tenant_id=acme', {
      mfa_challenge_token: 'challenge',
    })
  })

  it('sends email OTP with client context', async () => {
    await sendMFALoginEmailOtp('challenge', { clientId: 'identity-client' })

    expect(post).toHaveBeenCalledWith(
      '/login/mfa/send-email-otp?client_id=identity-client',
      { mfa_challenge_token: 'challenge' },
      { headers: TOKEN_DELIVERY_HEADER },
    )
  })

  it('begins WebAuthn with tenant context', async () => {
    await beginMFALoginWebAuthn('challenge', { tenantId: 'acme' })

    expect(post).toHaveBeenCalledWith('/login/mfa/webauthn/begin?tenant_id=acme', {
      mfa_challenge_token: 'challenge',
    })
  })
})

describe('envelope failures keep their copy', () => {
  beforeEach(() => {
    vi.mocked(get).mockReset()
    vi.mocked(post).mockReset()
  })

  it('sendMagicLink throws the server error, else the sign-in link copy', async () => {
    vi.mocked(post).mockResolvedValueOnce({ success: false, error: 'Unknown mailbox' })
    await expect(sendMagicLink('user@example.com')).rejects.toThrow('Unknown mailbox')
    vi.mocked(post).mockResolvedValueOnce({ success: false })
    await expect(sendMagicLink('user@example.com')).rejects.toThrow('Failed to send sign-in link')
  })

  it('beginMFALoginWebAuthn throws the server error, else the WebAuthn copy', async () => {
    vi.mocked(post).mockResolvedValueOnce({ success: false, error: 'Challenge expired' })
    await expect(beginMFALoginWebAuthn('challenge')).rejects.toThrow('Challenge expired')
    vi.mocked(post).mockResolvedValueOnce({ success: true })
    await expect(beginMFALoginWebAuthn('challenge')).rejects.toThrow('Failed to begin WebAuthn authentication')
  })

  it('fetchRegistrationContext throws the server message, else the registration copy', async () => {
    vi.mocked(get).mockResolvedValueOnce({ success: false, message: 'Unknown flow' })
    await expect(fetchRegistrationContext('app', 'beta')).rejects.toThrow('Unknown flow')
    vi.mocked(get).mockResolvedValueOnce({ success: true })
    await expect(fetchRegistrationContext('app')).rejects.toThrow(ApiError)
    vi.mocked(get).mockResolvedValueOnce({ success: true })
    await expect(fetchRegistrationContext('app')).rejects.toThrow('Failed to load registration context')
    expect(get).toHaveBeenLastCalledWith('/registration_context?client_id=app')
  })
})

describe('session reads', () => {
  const account = { user_id: 'u-1', email: 'user@example.com' }

  beforeEach(() => {
    vi.mocked(get).mockReset()
  })

  it('validateAuthentication returns the account, or null for an answer without one', async () => {
    vi.mocked(get).mockResolvedValueOnce({ success: true, data: account })
    await expect(validateAuthentication()).resolves.toEqual(account)
    vi.mocked(get).mockResolvedValueOnce({ success: false })
    await expect(validateAuthentication()).resolves.toBeNull()
  })

  it('validateAuthentication treats 401/403 as no session and rethrows anything else', async () => {
    vi.mocked(get).mockRejectedValueOnce({ status: 401 })
    await expect(validateAuthentication()).resolves.toBeNull()
    const outage = { status: 503 }
    vi.mocked(get).mockRejectedValueOnce(outage)
    await expect(validateAuthentication()).rejects.toBe(outage)
  })

  it('fetchAccount returns null for an answer without an account or a failed call', async () => {
    vi.mocked(get).mockResolvedValueOnce({ success: true, data: account })
    await expect(fetchAccount()).resolves.toEqual(account)
    vi.mocked(get).mockResolvedValueOnce({ success: true })
    await expect(fetchAccount()).resolves.toBeNull()
    vi.mocked(get).mockRejectedValueOnce(new Error('offline'))
    await expect(fetchAccount()).resolves.toBeNull()
  })
})

describe('email verification and SMS sign-in', () => {
  beforeEach(() => {
    vi.mocked(post).mockReset()
    vi.mocked(post).mockResolvedValue({ success: true })
  })

  it('verifies and resends the sign-up code', async () => {
    await verifyEmail('user@example.com', '123456')
    expect(post).toHaveBeenCalledWith(expect.stringMatching(/^\/email-verification\/verify\?/), { email: 'user@example.com', otp: '123456' })
    await sendEmailVerification('user@example.com')
    expect(post).toHaveBeenCalledWith(expect.stringMatching(/^\/email-verification\/send\?/), { email: 'user@example.com' })
  })

  it('sends and verifies an SMS sign-in code with cookie delivery', async () => {
    await sendSMSLoginCode('+15550100')
    expect(post).toHaveBeenCalledWith(expect.stringMatching(/^\/sms-login\/send\?/), { phone: '+15550100' })
    await verifySMSLogin('+15550100', '123456')
    expect(post).toHaveBeenCalledWith(
      expect.stringMatching(/^\/sms-login\/verify\?/),
      { phone: '+15550100', otp: '123456' },
      { headers: TOKEN_DELIVERY_HEADER },
    )
  })
})

// AUN-023: the server refuses an "@" in a username, so the forms send none and
// the server derives it from the email.
describe('register and registerInvite send no username', () => {
  beforeEach(() => {
    vi.mocked(post).mockReset()
    vi.mocked(post).mockResolvedValue({ success: true })
  })

  it('register posts the email without a username', async () => {
    await register({ email: 'x@e2e.test', password: 'pw', fullname: ' Ada ' })
    const body = vi.mocked(post).mock.calls[0][1] as Record<string, unknown>
    expect(body).toEqual({ email: 'x@e2e.test', password: 'pw', fullname: 'Ada' })
    expect(body).not.toHaveProperty('username')
  })

  it('registerInvite posts only the password unless a username is given', async () => {
    const query = { invite_token: 't', expires: '1', sig: 's' }
    await registerInvite({ password: 'pw' }, query)
    expect(vi.mocked(post).mock.calls[0][1]).toEqual({ password: 'pw' })
    await registerInvite({ username: 'ada', password: 'pw' }, query)
    expect(vi.mocked(post).mock.calls[1][1]).toEqual({ username: 'ada', password: 'pw' })
  })
})
