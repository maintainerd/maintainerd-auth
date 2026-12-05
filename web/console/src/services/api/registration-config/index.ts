import { get, put } from '@/services'
import type {
  RegistrationConfig,
  RegistrationConfigPayload,
  RegistrationConfigResponse,
} from './types'
import { assertSuccess } from '../_lib/unwrap'

const API_ENDPOINTS = {
  REGISTRATION_CONFIG: '/security-settings/registration',
}

export async function fetchRegistrationConfig(): Promise<RegistrationConfig> {
  const response = await get<RegistrationConfigResponse>(API_ENDPOINTS.REGISTRATION_CONFIG)

  assertSuccess(response, 'components.services.failed.fetchRegistrationConfig')

  return response.data
}

export async function updateRegistrationConfig(
  data: RegistrationConfigPayload
): Promise<RegistrationConfig> {
  const response = await put<RegistrationConfigResponse>(
    API_ENDPOINTS.REGISTRATION_CONFIG,
    data
  )

  assertSuccess(response, 'components.services.failed.updateRegistrationConfig')

  return response.data
}
