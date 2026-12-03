import { useCallback } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import type { AccountEntity } from '@/services/api/auth/types'
import { useTenant } from '@/hooks/useTenant'
import { finishAuthStep } from '@/utils/oauthContinuation'
import { getRequestId } from '@/utils/oauthRedirect'

/**
 * The one continuation every sign-in method ends with (password, MFA, SMS,
 * recovery code): the next registration detour, the pending authorize request
 * (request_id / return_to from the current URL), or the account home.
 */
export function useFinishSignIn() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { currentTenant } = useTenant()

  return useCallback((account: AccountEntity | null | undefined) => finishAuthStep({
    account,
    tenant: currentTenant,
    requestId: getRequestId(searchParams),
    returnTo: searchParams.get('return_to'),
    navigate,
  }), [currentTenant, navigate, searchParams])
}
