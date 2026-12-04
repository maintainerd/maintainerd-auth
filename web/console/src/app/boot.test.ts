import { describe, expect, it, vi } from 'vitest'
import { configureStore } from '@reduxjs/toolkit'
import { authReducer } from '@/store/auth/reducers'
import { tenantReducer } from '@/store/tenant/reducers'
import type { TenantEntity } from '@/services/api/tenants/types'
import { bootAsync, resolveBootState } from './boot'

const tenantEntity = { name: 'acme' } as TenantEntity
const tenant = { currentTenant: tenantEntity, identityUrl: 'https://acme.identity.example', setupRoute: null, unavailableCode: null }
const resolve = (over: Partial<Parameters<typeof resolveBootState>[0]> = {}) =>
  resolveBootState({ pathname: '/dashboard', tenant, auth: { status: 'authenticated' }, identityFallback: '', ...over })

describe('resolveBootState', () => {
  it('is loading until the session verdict, the last step, is in', () => {
    expect(resolve({ auth: { status: 'unknown' } })).toEqual({ phase: 'loading' })
  })

  it('a confirmed session is ready; a definite no-session is anonymous', () => {
    expect(resolve()).toEqual({ phase: 'ready' })
    expect(resolve({ auth: { status: 'anonymous' } })).toEqual({ phase: 'anonymous' })
  })

  it('a fresh install goes to the wizard step, without waiting for the session', () => {
    const fresh = { ...tenant, currentTenant: null, setupRoute: '/setup/tenant' }
    expect(resolve({ pathname: '/', tenant: fresh, auth: { status: 'unknown' } })).toEqual({ phase: 'setup-required', route: '/setup/tenant' })
  })

  it('the wizard renders on its own paths whatever the tenant', () => {
    const fresh = { ...tenant, currentTenant: null, setupRoute: '/setup/tenant', unavailableCode: 'tenant_unavailable' }
    expect(resolve({ pathname: '/setup/tenant', tenant: fresh, auth: { status: 'anonymous' } })).toEqual({ phase: 'anonymous' })
    expect(resolve({ pathname: '/setup/tenant', tenant: fresh, auth: { status: 'unknown' } })).toEqual({ phase: 'loading' })
  })

  it('an unavailable tenant is one screen, before anything else', () => {
    const suspended = { ...tenant, unavailableCode: 'maintenance_mode' }
    expect(resolve({ tenant: suspended, auth: { status: 'unknown' } })).toEqual({ phase: 'tenant-unavailable', code: 'maintenance_mode' })
  })

  it('no tenant after boot is an outage, on public pages too', () => {
    const none = { ...tenant, currentTenant: null }
    expect(resolve({ tenant: none })).toEqual({ phase: 'service-unavailable' })
    expect(resolve({ pathname: '/login', tenant: none, auth: { status: 'anonymous' } })).toEqual({ phase: 'service-unavailable' })
  })

  it('an undetermined session is an outage on protected pages, never anonymous', () => {
    expect(resolve({ auth: { status: 'error' } })).toEqual({ phase: 'service-unavailable' })
    expect(resolve({ pathname: '/login', auth: { status: 'error' } })).toEqual({ phase: 'anonymous' })
  })

  it('no identity origin anywhere is a configuration error, not a guessed host', () => {
    expect(resolve({ tenant: { ...tenant, identityUrl: null } })).toEqual({ phase: 'misconfigured' })
    expect(resolve({ tenant: { ...tenant, identityUrl: null }, identityFallback: 'https://id.example' })).toEqual({ phase: 'ready' })
  })
})

vi.mock('@/services/api/tenants', () => ({ fetchTenantBootstrap: vi.fn() }))
vi.mock('@/services/api/setup', () => ({ getSetupStatus: vi.fn() }))
vi.mock('@/services', () => ({ validateAuthentication: vi.fn(), fetchAccount: vi.fn() }))

describe('bootAsync', () => {
  it('resolves the tenant, asks setup only when there is none, then reads the session', async () => {
    const { fetchTenantBootstrap } = await import('@/services/api/tenants')
    const { getSetupStatus } = await import('@/services/api/setup')
    const { validateAuthentication } = await import('@/services')
    const calls: string[] = []
    vi.mocked(fetchTenantBootstrap).mockImplementation(async () => { calls.push('tenant'); throw new Error('Unknown domain') })
    vi.mocked(getSetupStatus).mockImplementation(async () => {
      calls.push('setup')
      return { success: true, data: { is_tenant_setup: false, is_admin_setup: false, is_profile_setup: false, is_setup_complete: false } } as never
    })
    vi.mocked(validateAuthentication).mockImplementation(async () => { calls.push('session'); return null })

    const store = configureStore({ reducer: { auth: authReducer, tenant: tenantReducer } })
    await store.dispatch(bootAsync('/'))

    expect(calls).toEqual(['tenant', 'setup', 'session'])
    expect(store.getState().tenant.setupRoute).toBe('/setup/tenant')
    expect(store.getState().auth.status).toBe('anonymous')
  })
})
