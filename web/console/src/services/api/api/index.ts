/**
 * API API
 * Handles API-related API calls
 */

import { get, post, put, deleteRequest } from '../client'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type {
  Api,
  ApiListResponse,
  ApiQueryParams,
  CreateApiRequest,
  UpdateApiRequest,
  UpdateApiStatusRequest
} from './types'
import { unwrap, assertSuccess } from '../_lib/unwrap'

/**
 * Fetch APIs with optional filters and pagination
 */
export async function fetchApis(params?: ApiQueryParams): Promise<ApiListResponse> {
  const queryParams = new URLSearchParams()

  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }

  const endpoint = `${API_ENDPOINTS.API}${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<ApiListResponse>>(endpoint)

  return unwrap(response, 'components.services.failed.fetchAPIs')
}

/**
 * Fetch a single API by ID
 */
export async function fetchApiById(apiId: string): Promise<Api> {
  const endpoint = `${API_ENDPOINTS.API}/${apiId}`
  const response = await get<ApiResponse<Api>>(endpoint)

  return unwrap(response, 'components.services.failed.fetchAPI')
}

/**
 * Create a new API
 */
export async function createApi(data: CreateApiRequest): Promise<Api> {
  const endpoint = API_ENDPOINTS.API
  const response = await post<ApiResponse<Api>>(endpoint, data)

  return unwrap(response, 'components.services.failed.createAPI')
}

/**
 * Update an existing API
 */
export async function updateApi(apiId: string, data: UpdateApiRequest): Promise<Api> {
  const endpoint = `${API_ENDPOINTS.API}/${apiId}`
  const response = await put<ApiResponse<Api>>(endpoint, data)

  return unwrap(response, 'components.services.failed.updateAPI')
}

/**
 * Delete an API
 */
export async function deleteApi(apiId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.API}/${apiId}`
  const response = await deleteRequest<ApiResponse<void>>(endpoint)

  assertSuccess(response, 'components.services.failed.deleteAPI')
}

/**
 * Update API status
 */
export async function updateApiStatus(apiId: string, data: UpdateApiStatusRequest): Promise<Api> {
  const endpoint = `${API_ENDPOINTS.API}/${apiId}/status`
  const response = await put<ApiResponse<Api>>(endpoint, data)

  return unwrap(response, 'components.services.failed.updateAPIStatus')
}
