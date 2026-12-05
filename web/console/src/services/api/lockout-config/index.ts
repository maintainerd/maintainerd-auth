import { get, put } from '@/services'
import type {
  LockoutConfig,
  LockoutConfigPayload,
  LockoutConfigResponse,
} from './types'
import { assertSuccess } from '../_lib/unwrap'

const API_ENDPOINTS = {
  LOCKOUT_CONFIG: '/security-settings/lockout',
}

export async function fetchLockoutConfig(): Promise<LockoutConfig> {
  const response = await get<LockoutConfigResponse>(API_ENDPOINTS.LOCKOUT_CONFIG)

  assertSuccess(response, 'components.services.failed.fetchLockoutConfig')

  return response.data
}

export async function updateLockoutConfig(
  data: LockoutConfigPayload
): Promise<LockoutConfig> {
  const response = await put<LockoutConfigResponse>(
    API_ENDPOINTS.LOCKOUT_CONFIG,
    data
  )

  assertSuccess(response, 'components.services.failed.updateLockoutConfig')

  return response.data
}
