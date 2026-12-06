import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ReactNode } from 'react'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import * as account from '@/services/api/account'
import { fetchOAuthConnections } from '@/services/api/oauth'
import {
  useCompleteIdentityLink,
  useLinkableConnections,
  useLinkedIdentities,
  useStartIdentityLink,
  useUnlinkIdentity,
} from './useLinkedIdentities'

vi.mock('@/services/api/account', () => ({
  fetchLinkedIdentities: vi.fn(),
  startIdentityLink: vi.fn(),
  completeIdentityLink: vi.fn(),
  unlinkIdentity: vi.fn(),
}))
vi.mock('@/services/api/oauth', () => ({ fetchOAuthConnections: vi.fn() }))

function setup() {
  const queryClient = createTestQueryClient()
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  )
  return { queryClient, wrapper }
}

describe('useLinkedIdentities hooks', () => {
  beforeEach(() => vi.clearAllMocks())

  it('reads the identities and the connections for the client', async () => {
    vi.mocked(account.fetchLinkedIdentities).mockResolvedValue([{ identity_id: 'i1', provider: 'google' }])
    vi.mocked(fetchOAuthConnections).mockResolvedValue({ connections: [] } as never)
    const { queryClient, wrapper } = setup()
    const { result } = renderHook(() => ({
      identities: useLinkedIdentities(),
      connections: useLinkableConnections('app'),
    }), { wrapper })

    await waitFor(() => expect(result.current.connections.isSuccess).toBe(true))
    await waitFor(() => expect(result.current.identities.data).toHaveLength(1))
    expect(fetchOAuthConnections).toHaveBeenCalledWith('app')
    expect(queryClient.getQueryData(['oauth', 'connections', 'app'])).toEqual({ connections: [] })
  })

  it('does not look up connections without a client', () => {
    const { wrapper } = setup()
    renderHook(() => useLinkableConnections(''), { wrapper })
    expect(fetchOAuthConnections).not.toHaveBeenCalled()
  })

  it('refreshes the identities after a link completes or is removed, not after a start', async () => {
    vi.mocked(account.startIdentityLink).mockResolvedValue({ authorization_url: 'https://idp', state: 's' })
    const { queryClient, wrapper } = setup()
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
    const onSuccess = vi.fn()
    const { result } = renderHook(() => ({
      start: useStartIdentityLink({ onSuccess }),
      complete: useCompleteIdentityLink(),
      unlink: useUnlinkIdentity(),
    }), { wrapper })

    await act(async () => {
      await result.current.start.mutateAsync('google')
    })
    expect(account.startIdentityLink).toHaveBeenCalledWith('google')
    expect(onSuccess).toHaveBeenCalledOnce()
    expect(invalidate).not.toHaveBeenCalled()

    await act(async () => {
      await result.current.complete.mutateAsync({ state: 's', code: 'c' })
      await result.current.unlink.mutateAsync('i1')
    })
    expect(account.completeIdentityLink).toHaveBeenCalledWith('s', 'c')
    expect(account.unlinkIdentity).toHaveBeenCalledWith('i1')
    expect(invalidate.mock.calls.map(([filters]) => filters?.queryKey)).toEqual([
      ['account', 'identities'],
      ['account', 'identities'],
    ])
  })
})
