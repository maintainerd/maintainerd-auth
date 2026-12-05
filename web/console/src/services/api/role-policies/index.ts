/**
 * Role ↔ policy attachments (IAM-008, UIX-007). A policy attached to a role
 * decides for every active user holding it. Writes are step-up gated and
 * refused on system roles; a caller may attach only a policy whose actions
 * they hold themselves (IAM-002).
 */

import { deleteRequest, get, post } from '../client'
import { API_ENDPOINTS } from '../config'
import { unwrap } from '../_lib/unwrap'
import type { ApiResponse } from '../types'
import type { Policy } from '../policies/types'
import type { Role } from '../roles/types'

export async function fetchRolePolicies(roleId: string): Promise<Policy[]> {
  return unwrap(await get<ApiResponse<Policy[]>>(`${API_ENDPOINTS.ROLE}/${roleId}/policies`), 'components.services.failed.listRolePolicies')
}

export async function fetchPolicyRoles(policyId: string): Promise<Role[]> {
  return unwrap(await get<ApiResponse<Role[]>>(`${API_ENDPOINTS.POLICY}/${policyId}/roles`), 'components.services.failed.listPolicyRoles')
}

export async function attachRolePolicy(roleId: string, policyId: string): Promise<void> {
  await post(`${API_ENDPOINTS.ROLE}/${roleId}/policies/${policyId}`)
}

export async function detachRolePolicy(roleId: string, policyId: string): Promise<void> {
  await deleteRequest(`${API_ENDPOINTS.ROLE}/${roleId}/policies/${policyId}`)
}
