import { get } from '../client'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type { AuthEventQueryParams, AuthEventListResponse, AuthEvent } from './types'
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
