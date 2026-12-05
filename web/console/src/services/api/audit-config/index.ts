import { get, put } from '@/services'
import type { AuditConfig, AuditConfigPayload, AuditConfigResponse } from './types'
import { assertSuccess } from '../_lib/unwrap'

export async function fetchAuditConfig(): Promise<AuditConfig> {
  const response = await get<AuditConfigResponse>('/tenant-settings/audit')
  assertSuccess(response, 'components.services.failed.fetchAuditConfig')
  return response.data
}

export async function updateAuditConfig(data: AuditConfigPayload): Promise<AuditConfig> {
  const response = await put<AuditConfigResponse>('/tenant-settings/audit', data)
  assertSuccess(response, 'components.services.failed.updateAuditConfig')
  return response.data
}
