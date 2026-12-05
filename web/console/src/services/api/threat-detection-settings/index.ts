import { get, put } from '@/services'
import type {
  ThreatDetectionSettings,
  ThreatDetectionSettingsPayload,
  ThreatDetectionSettingsResponse,
} from './types'
import { assertSuccess } from '../_lib/unwrap'

const API_ENDPOINTS = {
  THREAT_SETTINGS: '/security-settings/threat',
}

export async function fetchThreatDetectionSettings(): Promise<ThreatDetectionSettings> {
  const response = await get<ThreatDetectionSettingsResponse>(API_ENDPOINTS.THREAT_SETTINGS)

  assertSuccess(response, 'components.services.failed.fetchThreatDetectionSettings')

  return response.data
}

export async function updateThreatDetectionSettings(
  data: ThreatDetectionSettingsPayload
): Promise<ThreatDetectionSettings> {
  const response = await put<ThreatDetectionSettingsResponse>(
    API_ENDPOINTS.THREAT_SETTINGS,
    data
  )

  assertSuccess(response, 'components.services.failed.updateThreatDetectionSettings')

  return response.data
}
