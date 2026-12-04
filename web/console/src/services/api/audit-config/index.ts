import { get, put } from '@/services'
import type { AuditConfig, AuditConfigPayload, AuditConfigResponse } from './types'
import { assertSuccess } from '../_lib/unwrap'

export async function fetchAuditConfig(): Promise<AuditConfig> {
  const response = await get<AuditConfigResponse>('/tenant-settings/audit')
  assertSuccess(response, 'fetch audit config')
  return response.data
}

export async function updateAuditConfig(data: AuditConfigPayload): Promise<AuditConfig> {
  const response = await put<AuditConfigResponse>('/tenant-settings/audit', data)
  assertSuccess(response, 'update audit config')
  return response.data
}
