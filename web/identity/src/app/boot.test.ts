import { describe, expect, it, vi } from 'vitest'
import { configureStore } from '@reduxjs/toolkit'
import { authReducer } from '@/store/auth/reducers'
import { tenantReducer } from '@/store/tenant/reducers'
import type { TenantEntity } from '@/services/api/tenants/types'
import { bootAsync, resolveBootState } from './boot'

const tenant = { currentTenant: { name: 'acme' } as TenantEntity, error: null }
const resolve = (over: Partial<Parameters<typeof resolveBootState>[0]> = {}) =>
  resolveBootState({ pathname: '/account/profile', tenant, auth: { status: 'authenticated' }, ...over })

describe('resolveBootState', () => {
  it('is loading until the session verdict, the last step, is in', () => {
    expect(resolve({ auth: { status: 'unknown' } })).toEqual({ phase: 'loading' })
  })

  it('renders once the verdict is in', () => {
    expect(resolve()).toEqual({ phase: 'ready' })
    expect(resolve({ pathname: '/login', auth: { status: 'anonymous' } })).toEqual({ phase: 'ready' })
  })

  it('an account page with an undetermined session is an outage, not a page with no account', () => {
    expect(resolve({ auth: { status: 'error' } })).toEqual({ phase: 'service-unavailable' })
    expect(resolve({ pathname: '/login-success', auth: { status: 'error' } })).toEqual({ phase: 'service-unavailable' })
    expect(resolve({ pathname: '/login', auth: { status: 'error' } })).toEqual({ phase: 'ready' })
  })

  it('a failed tenant lookup is an outage except on pages an explicit client can carry', () => {
    const down = { currentTenant: null, error: 'down' }
    expect(resolve({ tenant: down })).toEqual({ phase: 'service-unavailable' })
    for (const pathname of ['/login', '/magic-link', '/reset-password', '/register', '/oauth/authorize', '/service-unavailable']) {
      expect(resolve({ pathname, tenant: down, auth: { status: 'anonymous' } })).toEqual({ phase: 'ready' })
    }
  })
})

vi.mock('@/services', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/services')>()),
  fetchTenantBootstrap: vi.fn(),
  validateAuthentication: vi.fn(),
}))

describe('bootAsync', () => {
  it('resolves the tenant, then reads the session', async () => {
    const { fetchTenantBootstrap, validateAuthentication } = await import('@/services')
    const calls: string[] = []
    vi.mocked(fetchTenantBootstrap).mockImplementation(async (_host, clientId) => {
      calls.push(`tenant:${clientId}`)
      return { tenant: { tenant_id: 't', name: 'acme', display_name: 'Acme', description: '', is_system: false } } as never
    })
    vi.mocked(validateAuthentication).mockImplementation(async () => {
      calls.push('session')
      return null
    })

    const store = configureStore({ reducer: { auth: authReducer, tenant: tenantReducer } })
    await store.dispatch(bootAsync('client-abc'))

    expect(calls).toEqual(['tenant:client-abc', 'session'])
    expect(store.getState().tenant.currentTenant?.name).toBe('acme')
    expect(store.getState().auth.status).toBe('anonymous')
  })
})
