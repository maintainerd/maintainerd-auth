import { describe, it, expect, vi, beforeEach } from 'vitest'

const get = vi.fn()
vi.mock('../client', () => ({ get: (...a: unknown[]) => get(...a), protocolClient: { post: vi.fn() }, ensureCsrfToken: vi.fn() }))

import { validateAuthentication } from './index'

describe('validateAuthentication (UIX-005)', () => {
  beforeEach(() => {
    get.mockReset()
  })

  it('a suspended tenant is not "anonymous": it propagates for the boot layer', async () => {
    get.mockRejectedValue({ status: 403, code: 'tenant_unavailable' })
    await expect(validateAuthentication()).rejects.toMatchObject({ code: 'tenant_unavailable' })
  })

  it('a plain 403 or a 401 is anonymous', async () => {
    get.mockRejectedValueOnce(Object.assign(new Error('no'), { status: 403 }))
    await expect(validateAuthentication()).resolves.toBeNull()
    get.mockRejectedValueOnce(Object.assign(new Error('no'), { status: 401 }))
    await expect(validateAuthentication()).resolves.toBeNull()
  })
})
