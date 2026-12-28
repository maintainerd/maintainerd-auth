import { describe, expect, it, vi } from 'vitest'
import { QueryClient } from '@tanstack/react-query'
import type { TenantEntity } from '@/services/api/tenants/types'
import { ApiError } from '@/services/api/client'
import { authStatusOf, resolveBootState, sessionQuery, tenantQuery, unfinishedSetupQuery } from './boot'

const tenantEntity = { name: 'acme' } as TenantEntity
const tenant = { currentTenant: tenantEntity, identityUrl: 'https://acme.identity.example', setupRoute: null, unavailableCode: null, unknownHost: false }
const resolve = (over: Partial<Parameters<typeof resolveBootState>[0]> = {}) =>
  resolveBootState({ pathname: '/dashboard', isPublic: false, tenant, auth: { status: 'authenticated' }, identityFallback: '', ...over })

describe('resolveBootState', () => {
  it('is loading until the session verdict, the last step, is in', () => {
    expect(resolve({ auth: { status: 'unknown' } })).toEqual({ phase: 'loading' })
  })

  it('is loading until the tenant is resolved', () => {
    expect(resolve({ tenant: undefined, auth: { status: 'unknown' } })).toEqual({ phase: 'loading' })
  })

  it('a confirmed session is ready; a definite no-session is anonymous', () => {
    expect(resolve()).toEqual({ phase: 'ready' })
    expect(resolve({ auth: { status: 'anonymous' } })).toEqual({ phase: 'anonymous' })
  })

  it('a fresh install goes to the wizard step, without waiting for the session', () => {
    const fresh = { ...tenant, currentTenant: null, setupRoute: '/setup/tenant' }
    expect(resolve({ pathname: '/', tenant: fresh, auth: { status: 'unknown' } })).toEqual({ phase: 'setup-required', route: '/setup/tenant' })
  })

  it('a wizard left before its last step resumes there instead of offering a sign-in (UIX-333)', () => {
    const left = { auth: { status: 'anonymous' as const }, unfinishedSetup: '/setup/admin' }
    expect(resolve({ ...left, pathname: '/', isPublic: true })).toEqual({ phase: 'setup-required', route: '/setup/admin' })
    expect(resolve({ ...left, unfinishedSetup: null })).toEqual({ phase: 'anonymous' })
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
    expect(resolve({ pathname: '/login', isPublic: true, tenant: none, auth: { status: 'anonymous' } })).toEqual({ phase: 'service-unavailable' })
  })

  it('a host no tenant has is not an outage (MTN-025)', () => {
    const unknown = { ...tenant, currentTenant: null, unknownHost: true }
    expect(resolve({ tenant: unknown })).toEqual({ phase: 'unknown-address' })
    expect(resolve({ tenant: { ...unknown, setupRoute: '/setup/tenant' } })).toEqual({ phase: 'setup-required', route: '/setup/tenant' })
  })

  it('an undetermined session is an outage on protected pages, never anonymous', () => {
    expect(resolve({ auth: { status: 'error' } })).toEqual({ phase: 'service-unavailable' })
    expect(resolve({ pathname: '/login', isPublic: true, auth: { status: 'error' } })).toEqual({ phase: 'anonymous' })
  })

  it('no identity origin anywhere is a configuration error, not a guessed host', () => {
    expect(resolve({ tenant: { ...tenant, identityUrl: null } })).toEqual({ phase: 'misconfigured' })
    expect(resolve({ tenant: { ...tenant, identityUrl: null }, identityFallback: 'https://id.example' })).toEqual({ phase: 'ready' })
  })
})

vi.mock('@/services/api/tenants', () => ({ fetchTenantBootstrap: vi.fn() }))
vi.mock('@/services/api/setup', () => ({ getSetupStatus: vi.fn() }))
vi.mock('@/services', () => ({ validateAuthentication: vi.fn(), fetchAccount: vi.fn() }))

const client = () => new QueryClient({ defaultOptions: { queries: { retry: false } } })

describe('tenantQuery', () => {
  it('asks setup only when the host resolves no tenant, and opens the wizard step', async () => {
    const { fetchTenantBootstrap } = await import('@/services/api/tenants')
    const { getSetupStatus } = await import('@/services/api/setup')
    const calls: string[] = []
    vi.mocked(fetchTenantBootstrap).mockImplementation(async () => { calls.push('tenant'); throw new Error('Unknown domain') })
    vi.mocked(getSetupStatus).mockImplementation(async () => {
      calls.push('setup')
      return { success: true, data: { is_tenant_setup: false, is_admin_setup: false, is_profile_setup: false, is_setup_complete: false } } as never
    })

    const result = await client().fetchQuery(tenantQuery)

    expect(calls).toEqual(['tenant', 'setup'])
    expect(result.setupRoute).toBe('/setup/tenant')
    expect(result.currentTenant).toBeNull()
  })

  it('an unreadable setup status after a failed lookup is an outage, not the wizard', async () => {
    const { fetchTenantBootstrap } = await import('@/services/api/tenants')
    const { getSetupStatus } = await import('@/services/api/setup')
    vi.mocked(fetchTenantBootstrap).mockRejectedValue(new Error('Unknown domain'))
    vi.mocked(getSetupStatus).mockRejectedValue(new Error('down'))

    const result = await client().fetchQuery(tenantQuery)

    expect(result).toMatchObject({ currentTenant: null, setupRoute: null, error: 'Unknown domain' })
  })

  it('a suspended tenant answering the bootstrap itself is the unavailable screen', async () => {
    const { fetchTenantBootstrap } = await import('@/services/api/tenants')
    const { getSetupStatus } = await import('@/services/api/setup')
    vi.mocked(getSetupStatus).mockClear()
    vi.mocked(fetchTenantBootstrap).mockRejectedValue(new ApiError({ message: 'not available', status: 403, code: 'tenant_unavailable' }))

    const result = await client().fetchQuery(tenantQuery)

    expect(result.unavailableCode).toBe('tenant_unavailable')
    expect(getSetupStatus).not.toHaveBeenCalled()
  })
})

describe('unfinishedSetupQuery', () => {
  it('names the admin step when only the tenant exists, and nothing once setup is complete', async () => {
    const { getSetupStatus } = await import('@/services/api/setup')
    const data = { is_tenant_setup: true, is_admin_setup: false, is_profile_setup: false, is_setup_complete: false }
    vi.mocked(getSetupStatus).mockResolvedValue({ success: true, data } as never)
    expect(await client().fetchQuery(unfinishedSetupQuery)).toBe('/setup/admin')
    vi.mocked(getSetupStatus).mockResolvedValue({ success: true, data: { ...data, is_setup_complete: true } } as never)
    expect(await client().fetchQuery(unfinishedSetupQuery)).toBeNull()
    // An admin without the completion mark: the wizard would send the visitor straight back.
    vi.mocked(getSetupStatus).mockResolvedValue({ success: true, data: { ...data, is_admin_setup: true } } as never)
    expect(await client().fetchQuery(unfinishedSetupQuery)).toBeNull()
  })
})

describe('sessionQuery', () => {
  it('maps the backend verdict onto the four session states', async () => {
    const { validateAuthentication } = await import('@/services')
    expect(authStatusOf({ status: 'pending' })).toBe('unknown')

    vi.mocked(validateAuthentication).mockResolvedValue(null)
    const anonymous = client()
    await anonymous.fetchQuery(sessionQuery)
    expect(authStatusOf(anonymous.getQueryState(sessionQuery.queryKey) as never)).toBe('anonymous')

    vi.mocked(validateAuthentication).mockResolvedValue({ user_id: 'u-1' } as never)
    const signedIn = client()
    await signedIn.fetchQuery(sessionQuery)
    expect(authStatusOf(signedIn.getQueryState(sessionQuery.queryKey) as never)).toBe('authenticated')

    // An unreachable backend is an unknown session, never an anonymous one.
    vi.mocked(validateAuthentication).mockRejectedValue(new Error('network down'))
    const down = client()
    await down.fetchQuery(sessionQuery).catch(() => undefined)
    expect(authStatusOf(down.getQueryState(sessionQuery.queryKey) as never)).toBe('error')
  })
})
