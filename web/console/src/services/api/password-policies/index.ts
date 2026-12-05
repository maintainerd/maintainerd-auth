import { get, put } from '@/services'
import type {
  PasswordPolicies,
  PasswordPoliciesPayload,
  PasswordPoliciesResponse,
} from './types'
import { assertSuccess } from '../_lib/unwrap'

const API_ENDPOINTS = {
  PASSWORD_POLICIES: '/security-settings/password',
}

export async function fetchPasswordPolicies(): Promise<PasswordPolicies> {
  const response = await get<PasswordPoliciesResponse>(API_ENDPOINTS.PASSWORD_POLICIES)

  assertSuccess(response, 'components.services.failed.fetchPasswordPolicies')

  return response.data
}

export async function updatePasswordPolicies(
  data: PasswordPoliciesPayload
): Promise<PasswordPolicies> {
  const response = await put<PasswordPoliciesResponse>(
    API_ENDPOINTS.PASSWORD_POLICIES,
    data
  )

  assertSuccess(response, 'components.services.failed.updatePasswordPolicies')

  return response.data
}
