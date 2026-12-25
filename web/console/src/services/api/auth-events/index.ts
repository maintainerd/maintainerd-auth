import { get } from '../client'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type { AuthEventExportFilters, AuthEventQueryParams, AuthEventListResponse, AuthEvent } from './types'
import { unwrap } from '../_lib/unwrap'

export async function fetchAuthEventCount(eventType: string): Promise<number> {
  const response = await get<ApiResponse<{ count: number }>>(
    `${API_ENDPOINTS.AUTH_EVENTS_COUNT}?event_type=${encodeURIComponent(eventType)}`
  )
  return response.success ? response.data?.count ?? 0 : 0
}

export async function fetchAuthEvents(params?: AuthEventQueryParams): Promise<AuthEventListResponse> {
  const queryParams = new URLSearchParams()

  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }

  const endpoint = `${API_ENDPOINTS.AUTH_EVENTS}${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<AuthEventListResponse>>(endpoint)

  return unwrap(response, 'components.services.failed.fetchAuthEvents')
}

export async function fetchAuthEventById(eventId: string): Promise<AuthEvent> {
  const endpoint = `${API_ENDPOINTS.AUTH_EVENTS}/${eventId}`
  const response = await get<ApiResponse<AuthEvent>>(endpoint)

  return unwrap(response, 'components.services.failed.fetchAuthEvent')
}

const EXPORT_FILTER_KEYS = [
  'category',
  'severity',
  'result',
  'event_type',
  'ip_address',
  'search',
  'date_from',
  'date_to',
] as const satisfies readonly (keyof AuthEventExportFilters)[]

export type AuthEventExportFormat = 'csv' | 'json'

/**
 * Exports the filtered events through the API client, so the call carries the
 * session and goes to the API base (a bare `window.open` hit the console's own
 * origin, UIX-279). Only the filters the endpoint accepts are sent.
 */
export async function exportAuthEvents(
  format: AuthEventExportFormat,
  filters: AuthEventExportFilters = {},
): Promise<Blob> {
  const queryParams = new URLSearchParams({ format })
  for (const key of EXPORT_FILTER_KEYS) {
    const value = filters[key]
    if (value) queryParams.append(key, value)
  }
  return get<Blob>(`${API_ENDPOINTS.AUTH_EVENTS_EXPORT}?${queryParams.toString()}`, { responseType: 'blob' })
}
