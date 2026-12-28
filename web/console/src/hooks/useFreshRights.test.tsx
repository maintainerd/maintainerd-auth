import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { sessionQuery } from '@/app/boot'
import { useFreshRights } from './useFreshRights'

const { fetchAccount } = vi.hoisted(() => ({ fetchAccount: vi.fn() }))
vi.mock('@/services', async (original) => ({ ...(await original<object>()), fetchAccount }))

const refused = Object.assign(new Error('Insufficient permissions'), { status: 403 })

describe('useFreshRights (UIX-353)', () => {
  let client: QueryClient
  const failQuery = (key: string, error: unknown = refused) =>
    client.fetchQuery({ queryKey: [key], queryFn: () => Promise.reject(error), retry: false }).catch(() => undefined)

  beforeEach(() => {
    fetchAccount.mockReset().mockResolvedValue({ user_id: 'u', permissions: [] })
    client = new QueryClient()
    client.setQueryData(sessionQuery.queryKey, { user_id: 'u', permissions: ['tenant:update'] } as never)
    renderHook(() => useFreshRights(), { wrapper: ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider> })
  })

  it('reads the account once for a burst of refusals and takes its rights', async () => {
    await Promise.all(['a', 'b', 'c'].map((key) => failQuery(key)))
    await waitFor(() => expect(client.getQueryData(sessionQuery.queryKey)).toEqual({ user_id: 'u', permissions: [] }))
    expect(fetchAccount).toHaveBeenCalledTimes(1)
  })

  it('does the same for a refused write', async () => {
    await client.getMutationCache().build(client, { mutationFn: () => Promise.reject(refused) }).execute(undefined).catch(() => undefined)
    expect(fetchAccount).toHaveBeenCalledTimes(1)
  })

  it('leaves the session alone after another error, or when the account cannot be read', async () => {
    await failQuery('gone', Object.assign(new Error('x'), { status: 404 }))
    expect(fetchAccount).not.toHaveBeenCalled()
    fetchAccount.mockRejectedValue(new Error('offline'))
    await failQuery('a')
    fetchAccount.mockResolvedValue(null)
    expect(client.getQueryData(sessionQuery.queryKey)).toEqual({ user_id: 'u', permissions: ['tenant:update'] })
  })
})
