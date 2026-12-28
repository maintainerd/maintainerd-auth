import { describe, expect, it, vi } from 'vitest'
import { QueryClient } from '@tanstack/react-query'
import { matchRoutes } from 'react-router-dom'
import type { TenantEntity } from '@/services/api/tenants/types'
import { routeHandleOf } from '@/utils/postAuthRoute'
import { routes } from './routes'
import { authStatusOf, bootKeys, checkSession, endSession, resolveBootState, routeLimitRedirects, sessionQuery, tenantQuery } from './boot'
import { setLimitRedirectHandler } from '@/services/api/client'

const tenant = { currentTenant: { name: 'acme' } as TenantEntity, error: null }
// The boot state for a path, with the handle the real route table declares for it.
const resolve = ({ pathname = '/account/profile', ...over }: { pathname?: string } & Partial<Omit<Parameters<typeof resolveBootState>[0], 'route'>> = {}) =>
  resolveBootState({
    route: routeHandleOf((matchRoutes(routes, pathname) ?? []).map((m) => ({ handle: m.route.handle }))),
    tenant,
    auth: { status: 'authenticated' },
    ...over,
  })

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
    expect(resolve({ pathname: '/account/deletion/cancel', auth: { status: 'error' } })).toEqual({ phase: 'ready' })
  })

  it('a failed tenant lookup is an outage except on pages an explicit client can carry', () => {
    const down = { currentTenant: null, error: 'down' }
    // The server answered: no tenant has this host (MTN-025).
    expect(resolve({ tenant: { ...down, error: Object.assign(new Error('tenant not found'), { status: 404 }) } })).toEqual({ phase: 'unknown-address' })
    expect(resolve({ tenant: down })).toEqual({ phase: 'service-unavailable' })
    for (const pathname of ['/login', '/magic-link', '/reset-password', '/register', '/oauth/authorize', '/service-unavailable']) {
      expect(resolve({ pathname, tenant: down, auth: { status: 'anonymous' } })).toEqual({ phase: 'ready' })
    }
  })
})

vi.mock('@/services/api/client', () => ({ setLimitRedirectHandler: vi.fn() }))

vi.mock('@/services', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/services')>()),
  fetchTenantBootstrap: vi.fn(),
  validateAuthentication: vi.fn(),
}))

const client = () => new QueryClient({ defaultOptions: { queries: { retry: false } } })

describe('checkSession', () => {
  const run = async (known: unknown, answer: unknown, fails = false) => {
    const { validateAuthentication } = await import('@/services')
    const ask = vi.mocked(validateAuthentication).mockReset()
    if (fails) ask.mockRejectedValue(new Error('down'))
    else ask.mockResolvedValue(answer as never)
    const queries = client()
    queries.setQueryData(bootKeys.session, known)
    queries.setQueryData(['account', 'profiles'], ['private'])
    await Promise.all([checkSession(queries), checkSession(queries)])
    return { calls: ask.mock.calls.length, session: queries.getQueryData(bootKeys.session), profiles: queries.getQueryData(['account', 'profiles']) }
  }
  const olga = { user_id: 'olga' }

  it('a session that ended elsewhere leaves nothing of the person behind', async () => {
    expect(await run(olga, null)).toEqual({ calls: 1, session: null, profiles: undefined })
  })

  it('nor does somebody else who signed in meanwhile see it', async () => {
    expect(await run(olga, { user_id: 'ivy' })).toEqual({ calls: 1, session: { user_id: 'ivy' }, profiles: undefined })
  })

  it('a live session stays, also when the server gives no verdict', async () => {
    expect(await run(olga, olga)).toEqual({ calls: 1, session: olga, profiles: ['private'] })
    expect(await run(olga, null, true)).toEqual({ calls: 1, session: olga, profiles: ['private'] })
  })

  it('asks nothing when nobody is signed in', async () => {
    expect((await run(null, null)).calls).toBe(0)
  })
})

describe('boot queries', () => {
  it('the tenant query sends the host and the client_id, and publishes the client context', async () => {
    const { fetchTenantBootstrap } = await import('@/services')
    const { resolvePublicAuthContext } = await import('@/utils/clientContext')
    vi.mocked(fetchTenantBootstrap).mockResolvedValue({
      tenant: { tenant_id: 't', name: 'acme', display_name: 'Acme', description: '', is_system: false },
      client: { client_id: 'identity-default' },
    } as never)

    const result = await client().fetchQuery(tenantQuery('client-abc'))

    expect(fetchTenantBootstrap).toHaveBeenCalledWith(window.location.host, 'client-abc')
    expect(result.tenant.name).toBe('acme')
    expect(resolvePublicAuthContext({})).toEqual({ clientId: 'identity-default' })
  })

  it('the session query maps the backend verdict onto the four session states', async () => {
    const { validateAuthentication } = await import('@/services')
    expect(authStatusOf({ status: 'pending' })).toBe('unknown')

    vi.mocked(validateAuthentication).mockResolvedValue(null)
    const anonymous = client()
    await anonymous.fetchQuery(sessionQuery)
    expect(authStatusOf(anonymous.getQueryState(bootKeys.session) as never)).toBe('anonymous')

    vi.mocked(validateAuthentication).mockResolvedValue({ user_id: 'u-1' } as never)
    const signedIn = client()
    await signedIn.fetchQuery(sessionQuery)
    expect(authStatusOf(signedIn.getQueryState(bootKeys.session) as never)).toBe('authenticated')

    // An unreachable backend is an unknown session, never an anonymous one.
    vi.mocked(validateAuthentication).mockRejectedValue(new Error('network down'))
    const down = client()
    await down.fetchQuery(sessionQuery).catch(() => undefined)
    expect(authStatusOf(down.getQueryState(bootKeys.session) as never)).toBe('error')
  })

  it('ending the session drops every per-user query but keeps the host tenant', () => {
    const queryClient = client()
    queryClient.setQueryData(bootKeys.tenant, { tenant: { name: 'acme' } })
    queryClient.setQueryData(bootKeys.session, { user_id: 'u-1' })
    queryClient.setQueryData(['account', 'settings'], { language: 'fr' })

    endSession(queryClient)

    expect(queryClient.getQueryData(bootKeys.tenant)).toEqual({ tenant: { name: 'acme' } })
    expect(queryClient.getQueryData(bootKeys.session)).toBeNull()
    expect(queryClient.getQueryData(['account', 'settings'])).toBeUndefined()
  })
})

describe('routeLimitRedirects', () => {
  it('sends a suspended tenant and an outage to their pages, and unregisters', () => {
    const navigate = vi.fn()
    const unregister = routeLimitRedirects(navigate)
    const handler = vi.mocked(setLimitRedirectHandler).mock.calls[0][0]!

    handler({ kind: 'tenant_unavailable' })
    expect(navigate).toHaveBeenLastCalledWith('/tenant-unavailable', { replace: true })
    window.history.replaceState(null, '', '/login?client_id=app')
    handler({ kind: 'maintenance', message: 'Back at 5', until: 5 })
    expect(navigate).toHaveBeenLastCalledWith('/service-unavailable', {
      replace: true,
      state: { maintenance: { message: 'Back at 5', until: 5 }, from: '/login?client_id=app' },
    })
    // The status page never becomes its own way back.
    navigate.mockClear()
    window.history.replaceState(null, '', '/service-unavailable')
    handler({ kind: 'maintenance' })
    expect(navigate).not.toHaveBeenCalled()

    unregister()
    expect(setLimitRedirectHandler).toHaveBeenLastCalledWith(null)
  })
})
