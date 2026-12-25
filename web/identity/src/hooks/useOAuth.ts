import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  approveOAuthCIBA,
  approveOAuthDevice,
  authorizeOAuth,
  denyOAuthCIBA,
  denyOAuthDevice,
  endOAuthSession,
  exchangeAuthorizationCode,
  fetchClientName,
  fetchOAuthConsentChallenge,
  listOAuthConsentGrants,
  lookupOAuthCIBA,
  lookupOAuthDevice,
  revokeOAuthConsentGrant,
  submitOAuthConsent,
} from '@/services/api/oauth'
import type { OAuthConsentGrant } from '@/services/api/oauth/types'
import { requestStepUp } from '@/services/api/stepUp'

// A pure URL builder (no request): re-exported so the end-session page needs no service import.
export { oauthEndSessionURL } from '@/services/api/oauth'

export const oauthKeys = {
  all: ['oauth'] as const,
  consentChallenge: (challengeId: string) => [...oauthKeys.all, 'consent-challenge', challengeId] as const,
  cibaRequest: (authReqId: string) => [...oauthKeys.all, 'ciba-request', authReqId] as const,
  grants: () => [...oauthKeys.all, 'grants'] as const,
  // Kept as the end-session page's original key.
  clientName: (clientId: string | null) => ['client-name', clientId] as const,
}

// One-shot server records: fetched fresh on every mount, never retried or cached.
const ONE_SHOT = { retry: false, staleTime: 0, gcTime: 0 } as const

export function useOAuthConsentChallenge(challengeId: string) {
  return useQuery({
    queryKey: oauthKeys.consentChallenge(challengeId),
    queryFn: () => fetchOAuthConsentChallenge(challengeId),
    ...ONE_SHOT,
  })
}

export function useSubmitOAuthConsent() {
  return useMutation({
    mutationFn: ({ challengeId, approved }: { challengeId: string; approved: boolean }) =>
      submitOAuthConsent(challengeId, approved),
  })
}

// Wrapped so the service sees only its own argument, never TanStack's mutation context.
export function useAuthorizeOAuth() {
  return useMutation({ mutationFn: (query: string) => authorizeOAuth(query) })
}

export function useOAuthStepUp() {
  return useMutation({ mutationFn: () => requestStepUp() })
}

export function useExchangeAuthorizationCode() {
  return useMutation({
    mutationFn: (params: Parameters<typeof exchangeAuthorizationCode>[0]) => exchangeAuthorizationCode(params),
  })
}

export function useEndOAuthSession() {
  return useMutation({ mutationFn: (query: string) => endOAuthSession(query) })
}

export function useClientName(clientId: string | null, enabled: boolean) {
  return useQuery({
    queryKey: oauthKeys.clientName(clientId),
    queryFn: () => fetchClientName(clientId!),
    enabled: Boolean(clientId) && enabled,
    retry: false,
  })
}

// The user types the code, so a lookup is an action on demand rather than a keyed read.
export function useLookupOAuthDevice() {
  return useMutation({ mutationFn: (userCode: string) => lookupOAuthDevice(userCode) })
}

export function useDecideOAuthDevice() {
  return useMutation({
    mutationFn: ({ userCode, approved }: { userCode: string; approved: boolean }) =>
      approved ? approveOAuthDevice(userCode) : denyOAuthDevice(userCode),
  })
}

export function useOAuthCIBARequest(authReqId: string) {
  return useQuery({
    queryKey: oauthKeys.cibaRequest(authReqId),
    queryFn: () => lookupOAuthCIBA(authReqId),
    enabled: Boolean(authReqId),
    ...ONE_SHOT,
  })
}

export function useDecideOAuthCIBA() {
  return useMutation({
    mutationFn: ({ authReqId, approved }: { authReqId: string; approved: boolean }) =>
      approved ? approveOAuthCIBA(authReqId) : denyOAuthCIBA(authReqId),
  })
}

export function useOAuthConsentGrants() {
  return useQuery({
    queryKey: oauthKeys.grants(),
    queryFn: () => listOAuthConsentGrants(),
    ...ONE_SHOT,
  })
}

export function useRevokeOAuthConsentGrant() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (grantId: string) => revokeOAuthConsentGrant(grantId),
    // Drops the revoked grant locally, as the page did, instead of re-listing.
    onSuccess: (_data, grantId) => {
      queryClient.setQueryData<OAuthConsentGrant[]>(oauthKeys.grants(), (items) =>
        items?.filter((item) => item.consent_grant_id !== grantId),
      )
    },
  })
}
