import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ReactNode } from 'react'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { createTestQueryClient } from '@/test/utils'
import * as oauth from '@/services/api/oauth'
import { requestStepUp } from '@/services/api/stepUp'
import {
  oauthKeys,
  useAuthorizeOAuth,
  useDecideOAuthCIBA,
  useDecideOAuthDevice,
  useExchangeAuthorizationCode,
  useOAuthConsentGrants,
  useOAuthStepUp,
  useRevokeOAuthConsentGrant,
} from './useOAuth'

vi.mock('@/services/api/oauth', async () => {
  const actual = await vi.importActual<typeof import('@/services/api/oauth')>('@/services/api/oauth')
  return {
    ...actual,
    authorizeOAuth: vi.fn(),
    exchangeAuthorizationCode: vi.fn(),
    listOAuthConsentGrants: vi.fn(),
    revokeOAuthConsentGrant: vi.fn(),
    approveOAuthDevice: vi.fn(),
    denyOAuthDevice: vi.fn(),
    approveOAuthCIBA: vi.fn(),
    denyOAuthCIBA: vi.fn(),
  }
})
vi.mock('@/services/api/stepUp', () => ({ requestStepUp: vi.fn() }))

function setup() {
  const queryClient = createTestQueryClient()
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  )
  return { queryClient, wrapper }
}

const grant = (id: string) => ({ consent_grant_id: id, client_name: id, client_id: id, scopes: [], granted_at: '', updated_at: '' })

describe('useOAuth hooks', () => {
  beforeEach(() => vi.clearAllMocks())

  it('passes the service only its own arguments', async () => {
    vi.mocked(oauth.authorizeOAuth).mockResolvedValue({ redirect_uri: 'https://app.example/cb' })
    vi.mocked(oauth.exchangeAuthorizationCode).mockResolvedValue(undefined)
    vi.mocked(requestStepUp).mockResolvedValue(undefined)
    const { wrapper } = setup()
    const { result } = renderHook(() => ({
      authorize: useAuthorizeOAuth(),
      exchange: useExchangeAuthorizationCode(),
      stepUp: useOAuthStepUp(),
    }), { wrapper })

    await act(async () => {
      await result.current.authorize.mutateAsync('client_id=app')
      await result.current.exchange.mutateAsync({ clientId: 'c', code: 'x', redirectUri: 'r', codeVerifier: 'v' })
      await result.current.stepUp.mutateAsync()
    })

    expect(vi.mocked(oauth.authorizeOAuth).mock.calls).toEqual([['client_id=app']])
    expect(vi.mocked(oauth.exchangeAuthorizationCode).mock.calls).toEqual([[{ clientId: 'c', code: 'x', redirectUri: 'r', codeVerifier: 'v' }]])
    expect(requestStepUp).toHaveBeenCalledTimes(1)
  })

  it('routes device and CIBA decisions to approve or deny', async () => {
    const { wrapper } = setup()
    const { result } = renderHook(() => ({ device: useDecideOAuthDevice(), ciba: useDecideOAuthCIBA() }), { wrapper })

    await act(async () => {
      await result.current.device.mutateAsync({ userCode: 'D1', approved: true })
      await result.current.device.mutateAsync({ userCode: 'D2', approved: false })
      await result.current.ciba.mutateAsync({ authReqId: 'C1', approved: true })
      await result.current.ciba.mutateAsync({ authReqId: 'C2', approved: false })
    })

    expect(oauth.approveOAuthDevice).toHaveBeenCalledWith('D1')
    expect(oauth.denyOAuthDevice).toHaveBeenCalledWith('D2')
    expect(oauth.approveOAuthCIBA).toHaveBeenCalledWith('C1')
    expect(oauth.denyOAuthCIBA).toHaveBeenCalledWith('C2')
  })

  it('drops a revoked grant from the cached list without re-listing', async () => {
    vi.mocked(oauth.listOAuthConsentGrants).mockResolvedValue([grant('g1'), grant('g2')])
    vi.mocked(oauth.revokeOAuthConsentGrant).mockResolvedValue(undefined)
    const { wrapper, queryClient } = setup()
    const { result } = renderHook(() => ({ list: useOAuthConsentGrants(), revoke: useRevokeOAuthConsentGrant() }), { wrapper })

    await waitFor(() => expect(result.current.list.data).toHaveLength(2))
    await act(async () => {
      await result.current.revoke.mutateAsync('g1')
    })

    expect(oauth.revokeOAuthConsentGrant).toHaveBeenCalledWith('g1')
    expect(queryClient.getQueryData(oauthKeys.grants())).toEqual([grant('g2')])
    expect(oauth.listOAuthConsentGrants).toHaveBeenCalledTimes(1)
  })
})
