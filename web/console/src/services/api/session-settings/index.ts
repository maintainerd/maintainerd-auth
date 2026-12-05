import { get, put } from '@/services'
import type {
  SessionSettings,
  SessionSettingsPayload,
  SessionSettingsResponse,
} from './types'
import { assertSuccess } from '../_lib/unwrap'

const API_ENDPOINTS = {
  SESSION_SETTINGS: '/security-settings/session',
}

export async function fetchSessionSettings(): Promise<SessionSettings> {
  const response = await get<SessionSettingsResponse>(API_ENDPOINTS.SESSION_SETTINGS)

  assertSuccess(response, 'components.services.failed.fetchSessionSettings')

  return response.data
}

export async function updateSessionSettings(
  data: SessionSettingsPayload
): Promise<SessionSettings> {
  const response = await put<SessionSettingsResponse>(
    API_ENDPOINTS.SESSION_SETTINGS,
    data
  )

  assertSuccess(response, 'components.services.failed.updateSessionSettings')

  return response.data
}
