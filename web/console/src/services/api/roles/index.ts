/**
 * Role API
 * Handles Role-related API calls
 */

import { get, post, put, deleteRequest } from '../client'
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

/**
 * Fetch Roles with optional filters and pagination
 */
export async function fetchRoles(params?: RoleQueryParams): Promise<RoleListResponse> {
  const queryParams = new URLSearchParams()

  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }

  const endpoint = `${API_ENDPOINTS.ROLE}${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<RoleListResponse>>(endpoint)

  return unwrap(response, 'fetch Roles')
}

/**
 * Fetch a single Role by ID
 */
export async function fetchRoleById(roleId: string): Promise<RoleResponse> {
  const endpoint = `${API_ENDPOINTS.ROLE}/${roleId}`
  const response = await get<ApiResponse<RoleResponse>>(endpoint)

  return unwrap(response, 'fetch Role')
}

/**
 * Create a new Role
 */
export async function createRole(data: CreateRoleRequest): Promise<RoleResponse> {
  const response = await post<ApiResponse<RoleResponse>>(API_ENDPOINTS.ROLE, data)

  return unwrap(response, 'create Role')
}

/**
 * Update an existing Role
 */
export async function updateRole(
  roleId: string,
  data: UpdateRoleRequest
): Promise<RoleResponse> {
  const endpoint = `${API_ENDPOINTS.ROLE}/${roleId}`
  const response = await put<ApiResponse<RoleResponse>>(endpoint, data)

  return unwrap(response, 'update Role')
}

/**
 * Delete a Role
 */
export async function deleteRole(roleId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.ROLE}/${roleId}`
  const response = await deleteRequest<ApiResponse<void>>(endpoint)

  assertSuccess(response, 'delete Role')
}

/**
 * Update Role status
 */
export async function updateRoleStatus(
  roleId: string,
  data: UpdateRoleStatusRequest
): Promise<RoleResponse> {
  const endpoint = `${API_ENDPOINTS.ROLE}/${roleId}/status`
  const response = await put<ApiResponse<RoleResponse>>(endpoint, data)

  return unwrap(response, 'update Role status')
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

  return unwrap(response, 'fetch role permissions')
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

  assertSuccess(response, 'add permissions to role')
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

  assertSuccess(response, 'remove permission from role')
}
