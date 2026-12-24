import { get } from '../client'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type { AuditLogQueryParams, AuditLogListResponse, AuditLogEntry } from './types'
import { unwrap } from '../_lib/unwrap'

export async function fetchAuditLog(params?: AuditLogQueryParams): Promise<AuditLogListResponse> {
  const queryParams = new URLSearchParams()
  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }
  const endpoint = `${API_ENDPOINTS.MANAGEMENT_AUDIT_LOG}${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<AuditLogListResponse>>(endpoint)
  return unwrap(response, 'components.services.failed.fetchAuditLog')
}

export async function fetchAuditLogEntry(uuid: string): Promise<AuditLogEntry> {
  const endpoint = `${API_ENDPOINTS.MANAGEMENT_AUDIT_LOG}/${uuid}`
  const response = await get<ApiResponse<AuditLogEntry>>(endpoint)
  return unwrap(response, 'components.services.failed.fetchAuditLogEntry')
}

/** The distinct resource types the tenant's log holds (UIX-274). */
export async function fetchAuditLogResourceTypes(): Promise<string[]> {
  const response = await get<ApiResponse<string[]>>(`${API_ENDPOINTS.MANAGEMENT_AUDIT_LOG}/resource-types`)
  return unwrap(response, 'components.services.failed.fetchAuditLog')
}
