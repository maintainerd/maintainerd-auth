import { afterEach, describe, expect, it, vi } from 'vitest'
import { arrayBufferToBase64url, base64urlToBuffer, getAssertion, serializeCredential } from './webauthn'

const bytes = (...values: number[]) => new Uint8Array(values).buffer

describe('base64url', () => {
  it('round-trips bytes that need padding and the url-safe alphabet', () => {
    const buffer = bytes(0xfb, 0xff, 0xbf, 0x01)
    const encoded = arrayBufferToBase64url(buffer)
    expect(encoded).toBe('-_-_AQ')
    expect(new Uint8Array(base64urlToBuffer(encoded))).toEqual(new Uint8Array(buffer))
  })
})

describe('serializeCredential', () => {
  it('encodes an attestation for /webauthn/register/finish', () => {
    const cred = {
      id: 'cred',
      rawId: bytes(1),
      type: 'public-key',
      response: { clientDataJSON: bytes(2), attestationObject: bytes(3) },
    } as unknown as PublicKeyCredential
    expect(serializeCredential(cred)).toEqual({
      id: 'cred',
      rawId: 'AQ',
      type: 'public-key',
      response: { clientDataJSON: 'Ag', attestationObject: 'Aw' },
    })
  })
})

describe('getAssertion', () => {
  const options = { publicKey: { challenge: 'AQ', allowCredentials: [{ type: 'public-key' as const, id: 'Ag' }] } }

  afterEach(() => vi.unstubAllGlobals())

  function stubGet(get: () => Promise<unknown>) {
    vi.stubGlobal('navigator', { credentials: { get: vi.fn(get) } })
  }

  it('decodes the challenge and serializes the assertion', async () => {
    stubGet(() => Promise.resolve({
      id: 'cred',
      rawId: bytes(1),
      type: 'public-key',
      response: { authenticatorData: bytes(2), clientDataJSON: bytes(3), signature: bytes(4), userHandle: null },
    }))
    const result = await getAssertion(options)
    expect(result.response).toEqual({ authenticatorData: 'Ag', clientDataJSON: 'Aw', signature: 'BA', userHandle: undefined })
    const call = vi.mocked(navigator.credentials.get).mock.calls[0][0] as CredentialRequestOptions
    expect(new Uint8Array(call.publicKey!.challenge as ArrayBuffer)).toEqual(new Uint8Array([1]))
  })

  it('reports a dismissed prompt as cancelled', async () => {
    stubGet(() => Promise.reject(new DOMException('no', 'NotAllowedError')))
    await expect(getAssertion(options)).rejects.toThrow('Passkey verification was cancelled')
  })

  it('reports an empty result as cancelled', async () => {
    stubGet(() => Promise.resolve(null))
    await expect(getAssertion(options)).rejects.toThrow('Passkey verification was cancelled')
  })

  it('passes any other failure through', async () => {
    stubGet(() => Promise.reject(new Error('boom')))
    await expect(getAssertion(options)).rejects.toThrow('boom')
  })
})
