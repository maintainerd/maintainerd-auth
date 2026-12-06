import { useQuery } from '@tanstack/react-query'
import { fetchInviteContext } from '@/services/api/auth'

const inviteKeys = {
  context: (inviteToken: string) => ['invite', 'context', inviteToken] as const,
}

/**
 * The pending invite behind a signed invite link, checked before the form
 * renders. Read afresh on every visit and never retried: a revoked or expired
 * invite (410) is the answer, not a blip.
 */
export function useInviteContext(inviteToken: string) {
  return useQuery({
    queryKey: inviteKeys.context(inviteToken),
    queryFn: () => fetchInviteContext(inviteToken),
    enabled: Boolean(inviteToken),
    retry: false,
    staleTime: 0,
    gcTime: 0,
  })
}
