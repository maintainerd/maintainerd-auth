/**
 * Role API
 * Handles Role-related API calls
 */

import { get, post, put, deleteRequest } from '../client'
import { createResourceApi } from '../_lib/resource'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type {
  RoleListResponse,
  RoleQueryParams,
  RoleResponse,
  CreateRoleRequest,
  UpdateRoleRequest,
  UpdateRoleStatusRequest,
  RolePermissionsListResponse,
  AddRolePermissionsRequest
} from './types'
import { unwrap, assertSuccess } from '../_lib/unwrap'

const roleResource = createResourceApi<RoleResponse, CreateRoleRequest, UpdateRoleRequest, RoleListResponse>(API_ENDPOINTS.ROLE, {
  list: 'components.services.failed.fetchRoles',
  getById: 'components.services.failed.fetchRole',
  create: 'components.services.failed.createRole',
  update: 'components.services.failed.updateRole',
  remove: 'components.services.failed.deleteRole',
})

export const fetchRoles = (params?: RoleQueryParams): Promise<RoleListResponse> =>
  roleResource.list(params as Record<string, unknown> | undefined)
export const fetchRoleById = (roleId: string): Promise<RoleResponse> => roleResource.getById(roleId)
export const createRole = (data: CreateRoleRequest): Promise<RoleResponse> => roleResource.create(data)
export const updateRole = (roleId: string, data: UpdateRoleRequest): Promise<RoleResponse> =>
  roleResource.update(roleId, data)
export const deleteRole = (roleId: string): Promise<void> => roleResource.remove(roleId)

/**
 * Update Role status
 */
export async function updateRoleStatus(
  roleId: string,
  data: UpdateRoleStatusRequest
): Promise<RoleResponse> {
  const endpoint = `${API_ENDPOINTS.ROLE}/${roleId}/status`
  const response = await put<ApiResponse<RoleResponse>>(endpoint, data)

  return unwrap(response, 'components.services.failed.updateRoleStatus')
}

/**
 * Fetch permissions for a specific role
 */
export async function fetchRolePermissions(
  roleId: string,
  params?: {
    status?: string
    page?: number
    limit?: number
    sort_by?: string
    sort_order?: 'asc' | 'desc'
  }
): Promise<RolePermissionsListResponse> {
  const queryParams = new URLSearchParams()

  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }

  const endpoint = `${API_ENDPOINTS.ROLE}/${roleId}/permissions${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<RolePermissionsListResponse>>(endpoint)

  return unwrap(response, 'components.services.failed.fetchRolePermissions')
}

/**
 * Add permissions to a role
 */
export async function addRolePermissions(
  roleId: string,
  data: AddRolePermissionsRequest
): Promise<void> {
  const endpoint = `${API_ENDPOINTS.ROLE}/${roleId}/permissions`
  const response = await post<ApiResponse<void>>(endpoint, data)

  assertSuccess(response, 'components.services.failed.addPermissionsToRole')
}

/**
 * Remove a permission from a role
 */
export async function removeRolePermission(
  roleId: string,
  permissionId: string
): Promise<void> {
  const endpoint = `${API_ENDPOINTS.ROLE}/${roleId}/permissions/${permissionId}`
  const response = await deleteRequest<ApiResponse<void>>(endpoint)

  assertSuccess(response, 'components.services.failed.removePermissionFromRole')
}
