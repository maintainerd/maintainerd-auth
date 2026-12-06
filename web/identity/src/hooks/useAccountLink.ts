/**
 * Linking a federated identity to the signed-in account after a social
 * sign-in collided with it.
 */

import { useMutation, useQuery } from '@tanstack/react-query'
import { confirmAccountLink, fetchAccountLink, resumeBrokerSession } from '@/services/api/auth'

const accountLinkKeys = {
  link: (token: string) => ['account-link', token] as const,
}

/**
 * The pending link's upstream identity, read over a call bound to this
 * browser, never from the URL (IDP-003). It fails in any other browser.
 */
export function useAccountLink(token: string) {
  return useQuery({
    queryKey: accountLinkKeys.link(token),
    queryFn: () => fetchAccountLink(token),
    enabled: !!token,
    retry: false,
  })
}

/** Confirms the link, then resumes the brokered flow it interrupted. */
export function useConfirmAccountLink() {
  return useMutation({
    mutationFn: async ({ token, brokerSession }: { token: string; brokerSession: string }) => {
      await confirmAccountLink(token)
      return resumeBrokerSession({ broker_session_id: brokerSession, account_link_token: token })
    },
  })
}
