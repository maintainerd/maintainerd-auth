/**
 * API API
 * Handles API-related API calls
 */

import { put } from '../client'
import { createResourceApi } from '../_lib/resource'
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
import { unwrap } from '../_lib/unwrap'

const apiResource = createResourceApi<Api, CreateApiRequest, UpdateApiRequest, ApiListResponse>(API_ENDPOINTS.API, {
  list: 'components.services.failed.fetchAPIs',
  getById: 'components.services.failed.fetchAPI',
  create: 'components.services.failed.createAPI',
  update: 'components.services.failed.updateAPI',
  remove: 'components.services.failed.deleteAPI',
})

export const fetchApis = (params?: ApiQueryParams): Promise<ApiListResponse> =>
  apiResource.list(params as Record<string, unknown> | undefined)
export const fetchApiById = (apiId: string): Promise<Api> => apiResource.getById(apiId)
export const createApi = (data: CreateApiRequest): Promise<Api> => apiResource.create(data)
export const updateApi = (apiId: string, data: UpdateApiRequest): Promise<Api> =>
  apiResource.update(apiId, data)
export const deleteApi = (apiId: string): Promise<void> => apiResource.remove(apiId)

/**
 * Update API status
 */
export async function updateApiStatus(apiId: string, data: UpdateApiStatusRequest): Promise<Api> {
  const endpoint = `${API_ENDPOINTS.API}/${apiId}/status`
  const response = await put<ApiResponse<Api>>(endpoint, data)

  return unwrap(response, 'components.services.failed.updateAPIStatus')
}
