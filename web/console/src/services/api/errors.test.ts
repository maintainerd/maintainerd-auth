import { describe, it, expect, vi } from 'vitest'
import { AxiosError, type AxiosAdapter } from 'axios'
import { errorKind, onTenantUnavailable } from './errors'
import { get, isSilentError } from './client'

describe('errorKind (UIX-004)', () => {
  it.each([
    ['step_up_required', 403, 'step-up'],
    ['reauthentication_required', 403, 'session'],
    ['invalid_token', 401, 'session'],
    ['tenant_unavailable', 403, 'tenant-unavailable'],
    ['maintenance_mode', 503, 'tenant-unavailable'],
    ['tenant_managed_by_controller', 403, 'forbidden'],
    ['insufficient_scope', 403, 'forbidden'],
  ])('code %s → %s', (code, status, kind) => {
    expect(errorKind({ code, status })).toBe(kind)
  })

  it.each([
    [400, 'validation'],
    [401, 'session'],
    [403, 'forbidden'],
    [404, 'not-found'],
    [409, 'conflict'],
    [413, 'too-large'],
    [422, 'validation'],
    [429, 'rate-limited'],
    [500, 'unavailable'],
    [503, 'unavailable'],
    [0, 'unavailable'],
    [418, 'unknown'],
  ])('status %i → %s', (status, kind) => {
    expect(errorKind({ status })).toBe(kind)
  })
})

function failWith(status: number, data: unknown): AxiosAdapter {
  return async (config) => {
    throw new AxiosError('x', 'ERR_BAD_RESPONSE', config, null, { data, status, statusText: '', headers: {}, config })
  }
}

describe('API client error mapping (UIX-004, UIX-005)', () => {
  it('names the body limit on a 413', async () => {
    const err = (await get('/x', { adapter: failWith(413, {}) }).catch((e) => e)) as Error
    expect(err.message).toBe('The request is too large. The limit is 1 MiB.')
  })

  it('reads an RFC 6749 body: code from error, message from error_description', async () => {
    const err = (await get('/x', { adapter: failWith(400, { error: 'invalid_grant', error_description: 'code expired' }) })
      .catch((e) => e)) as { code?: string; message: string }
    expect(err.code).toBe('invalid_grant')
    expect(err.message).toBe('code expired')
  })

  it('reports tenant_unavailable once to the boot layer and shows no toast for it', async () => {
    const listener = vi.fn()
    const off = onTenantUnavailable(listener)
    const err = await get('/x', { adapter: failWith(403, { code: 'tenant_unavailable', error: 'Tenant unavailable' }) })
      .catch((e) => e)
    off()
    expect(listener).toHaveBeenCalledWith('tenant_unavailable')
    expect(isSilentError(err)).toBe(true)
  })

  it('a plain 403 stays a visible forbidden error', async () => {
    const err = await get('/x', { adapter: failWith(403, { error: 'Insufficient permissions' }) }).catch((e) => e)
    expect(errorKind(err)).toBe('forbidden')
    expect(isSilentError(err)).toBe(false)
  })
})
