import { get, put } from '@/services'
import type {
  MfaConfig,
  MfaConfigPayload,
  MfaConfigResponse,
} from './types'
import { assertSuccess } from '../_lib/unwrap'

const API_ENDPOINTS = {
  MFA_CONFIG: '/security-settings/mfa',
}

export async function fetchMfaConfig(): Promise<MfaConfig> {
  const response = await get<MfaConfigResponse>(API_ENDPOINTS.MFA_CONFIG)

  assertSuccess(response, 'components.services.failed.fetchMFAConfig')

  return response.data
}

export async function updateMfaConfig(
  data: MfaConfigPayload
): Promise<MfaConfig> {
  const response = await put<MfaConfigResponse>(
    API_ENDPOINTS.MFA_CONFIG,
    data
  )

  assertSuccess(response, 'components.services.failed.updateMFAConfig')

  return response.data
}
