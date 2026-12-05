import { get, put } from '@/services'
import type { MaintenanceConfig, MaintenanceConfigPayload, MaintenanceConfigResponse } from './types'
import { assertSuccess } from '../_lib/unwrap'

export async function fetchMaintenanceConfig(): Promise<MaintenanceConfig> {
  const response = await get<MaintenanceConfigResponse>('/tenant-settings/maintenance')
  assertSuccess(response, 'components.services.failed.fetchMaintenanceConfig')
  return response.data
}

export async function updateMaintenanceConfig(data: MaintenanceConfigPayload): Promise<MaintenanceConfig> {
  const response = await put<MaintenanceConfigResponse>('/tenant-settings/maintenance', data)
  assertSuccess(response, 'components.services.failed.updateMaintenanceConfig')
  return response.data
}
