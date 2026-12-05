/**
 * Permission Service
 * Service layer for permission-related API calls
 */

import { get, post, put, deleteRequest } from '../client'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type {
  PermissionQueryParams,
  PermissionListResponse,
  PermissionEntity,
  CreatePermissionRequest,
  UpdatePermissionRequest,
} from './types'
import { unwrap, assertSuccess } from '../_lib/unwrap'

/**
 * Fetch permissions with optional filters and pagination
 */
export async function fetchPermissions(params?: PermissionQueryParams): Promise<PermissionListResponse> {
  const queryParams = new URLSearchParams()

  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }

  const endpoint = `${API_ENDPOINTS.PERMISSION}${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<PermissionListResponse>>(endpoint)

  return unwrap(response, 'components.services.failed.fetchPermissions')
}

/**
 * Create a new permission
 */
export async function createPermission(data: CreatePermissionRequest): Promise<PermissionEntity> {
  const endpoint = API_ENDPOINTS.PERMISSION
  const response = await post<ApiResponse<PermissionEntity>>(endpoint, data)

  return unwrap(response, 'components.services.failed.createPermission')
}

/**
 * Update an existing permission
 */
export async function updatePermission(permissionId: string, data: UpdatePermissionRequest): Promise<PermissionEntity> {
  const endpoint = `${API_ENDPOINTS.PERMISSION}/${permissionId}`
  const response = await put<ApiResponse<PermissionEntity>>(endpoint, data)

  return unwrap(response, 'components.services.failed.updatePermission')
}

/**
 * Delete a permission
 */
export async function deletePermission(permissionId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.PERMISSION}/${permissionId}`
  const response = await deleteRequest<ApiResponse<void>>(endpoint)

  assertSuccess(response, 'components.services.failed.deletePermission')
}
