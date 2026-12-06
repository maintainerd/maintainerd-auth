import { beforeEach, describe, expect, it, vi } from 'vitest'
import { deleteRequest, get, post, put } from '../client'
import {
  changePassword,
  completeIdentityLink,
  fetchLinkedIdentities,
  sendPhoneVerification,
  startIdentityLink,
  unlinkIdentity,
  verifyPhone,
} from './index'

vi.mock('../client', async () => {
  const actual = await vi.importActual<typeof import('../client')>('../client')
  return {
    ...actual,
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    deleteRequest: vi.fn(),
  }
})

describe('changePassword', () => {
  beforeEach(() => {
    vi.mocked(put).mockReset()
  })

  it('reports the server verdict verbatim', async () => {
    vi.mocked(put).mockResolvedValue({
      success: true,
      data: { other_sessions_revoked: true, reauthentication_required: true },
    })

    await expect(changePassword('old', 'new')).resolves.toEqual({
      other_sessions_revoked: true,
      reauthentication_required: true,
    })
  })

  // client.ts turns an empty 200 into `{ success: true }`. Defaulting the missing
  // body to all-false let the UI say "Password changed successfully" for a
  // response that never said so — and the user was then silently signed out.
  it('refuses to invent a verdict when the response carries no body', async () => {
    vi.mocked(put).mockResolvedValue({ success: true })

    await expect(changePassword('old', 'new')).rejects.toThrow(/could not confirm it/)
  })
})

describe('linked identities', () => {
  beforeEach(() => {
    vi.mocked(get).mockReset()
    vi.mocked(post).mockReset()
    vi.mocked(deleteRequest).mockReset()
  })

  it('lists identities, treating a missing body as none', async () => {
    vi.mocked(get).mockResolvedValue({ success: true })
    await expect(fetchLinkedIdentities()).resolves.toEqual([])
    expect(get).toHaveBeenCalledWith('/account/identities')
  })

  it('starts a link with the provider and this page as the return address', async () => {
    vi.mocked(post).mockResolvedValue({ success: true, data: { authorization_url: 'https://idp', state: 's' } })
    await expect(startIdentityLink('google')).resolves.toEqual({ authorization_url: 'https://idp', state: 's' })
    expect(post).toHaveBeenCalledWith('/account/identities/link/start', {
      provider_identifier: 'google',
      redirect_uri: `${window.location.origin}/account/identities`,
    })
  })

  it('refuses a start without an authorization URL', async () => {
    vi.mocked(post).mockResolvedValue({ success: true, data: { state: 's' } })
    await expect(startIdentityLink('google')).rejects.toThrow('Could not start linking')
  })

  it('completes and removes a link', async () => {
    vi.mocked(post).mockResolvedValue({ success: true })
    vi.mocked(deleteRequest).mockResolvedValue({ success: true })
    await completeIdentityLink('s', 'c')
    await unlinkIdentity('i1')
    expect(post).toHaveBeenCalledWith('/account/identities/link/callback', {
      state: 's',
      code: 'c',
      redirect_uri: `${window.location.origin}/account/identities`,
    })
    expect(deleteRequest).toHaveBeenCalledWith('/account/identities/i1')
  })

  it('reports a failed completion with the connect copy', async () => {
    vi.mocked(post).mockResolvedValue({ success: false })
    await expect(completeIdentityLink('s', 'c')).rejects.toThrow('Could not connect that account')
  })
})

describe('phone verification', () => {
  beforeEach(() => vi.mocked(post).mockReset())

  it('sends and verifies a code for the phone', async () => {
    vi.mocked(post).mockResolvedValue({ success: true })
    await sendPhoneVerification('+15551234567')
    await verifyPhone('+15551234567', '123456')
    expect(post).toHaveBeenNthCalledWith(1, '/account/phone/send-verification', { phone: '+15551234567' })
    expect(post).toHaveBeenNthCalledWith(2, '/account/phone/verify', { phone: '+15551234567', code: '123456' })
  })
})
