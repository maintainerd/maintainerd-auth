/**
 * Linked Identities Hooks
 * External sign-in providers connected to the signed-in account.
 */

import { useMutation, useQuery } from '@tanstack/react-query'
import {
  completeIdentityLink,
  fetchLinkedIdentities,
  startIdentityLink,
  unlinkIdentity,
} from '@/services/api/account'
import { fetchOAuthConnections } from '@/services/api/oauth'
import { accountKeys, useInvalidatingMutation, type MutationOptions } from './useAccount'

export function useLinkedIdentities() {
  return useQuery({ queryKey: accountKeys.identities(), queryFn: fetchLinkedIdentities })
}

/** The providers this client offers, so the user can pick one to connect. */
export function useLinkableConnections(clientId: string) {
  return useQuery({
    queryKey: ['oauth', 'connections', clientId],
    queryFn: () => fetchOAuthConnections(clientId),
    enabled: Boolean(clientId),
  })
}

export function useStartIdentityLink(options?: MutationOptions<{ authorization_url: string; state: string }, string>) {
  return useMutation({ ...options, mutationFn: (providerIdentifier: string) => startIdentityLink(providerIdentifier) })
}

export function useCompleteIdentityLink(options?: MutationOptions<void, { state: string; code: string }>) {
  return useInvalidatingMutation(
    accountKeys.identities(),
    ({ state, code }: { state: string; code: string }) => completeIdentityLink(state, code),
    options,
  )
}

export function useUnlinkIdentity(options?: MutationOptions<void, string>) {
  return useInvalidatingMutation(accountKeys.identities(), (uuid: string) => unlinkIdentity(uuid), options)
}
