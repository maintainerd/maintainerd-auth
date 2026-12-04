/**
 * Client API Service
 * Service for managing client-related API calls
 */

import { get, post, put, deleteRequest } from '../client'
import { API_ENDPOINTS } from '../config'
import type { ApiResponse } from '../types'
import type { Role } from '../roles/types'
import type {
  ClientQueryParams,
  ClientListResponse,
  ClientResponse,
  ClientCreateResponse,
  CreateClientRequest,
  UpdateClientRequest,
  UpdateClientStatusRequest,
  RotateClientSecretRequest,
  RotateClientSecretResponse,
  ClientConfig,
  ClientUrisResponse,
  ClientUri,
  CreateClientUriRequest,
  UpdateClientUriRequest,
  ReplaceClientUrisRequest,
  ClientApisResponse,
  AddClientApisRequest,
  AddClientApiPermissionsRequest,
  AddClientIdentityProviderRequest,
} from './types'
import { unwrap, assertSuccess } from '../_lib/unwrap'

/**
 * Fetch clients with optional filters and pagination
 */
export async function fetchClients(params?: ClientQueryParams): Promise<ClientListResponse> {
  const queryParams = new URLSearchParams()

  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') {
        queryParams.append(key, String(value))
      }
    })
  }

  const endpoint = `${API_ENDPOINTS.CLIENT}${queryParams.toString() ? `?${queryParams.toString()}` : ''}`
  const response = await get<ApiResponse<ClientListResponse>>(endpoint)

  return unwrap(response, 'fetch clients')
}

/**
 * Fetch a single client by ID
 */
export async function fetchClientById(clientId: string): Promise<ClientResponse> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}`
  const response = await get<ApiResponse<ClientResponse>>(endpoint)

  return unwrap(response, 'fetch client')
}

/**
 * Create a new client
 */
export async function createClient(data: CreateClientRequest): Promise<ClientCreateResponse> {
  const endpoint = API_ENDPOINTS.CLIENT
  const response = await post<ApiResponse<ClientCreateResponse>>(endpoint, data)

  return unwrap(response, 'create client')
}

/**
 * Update an existing client
 */
export async function updateClient(clientId: string, data: UpdateClientRequest): Promise<ClientResponse> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}`
  const response = await put<ApiResponse<ClientResponse>>(endpoint, data)

  return unwrap(response, 'update client')
}

/**
 * Delete a client
 */
export async function deleteClient(clientId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}`
  const response = await deleteRequest<ApiResponse<void>>(endpoint)

  assertSuccess(response, 'delete client')
}

/**
 * Connect an identity provider to an existing client.
 */
export async function addClientIdentityProvider(
  clientId: string,
  data: AddClientIdentityProviderRequest,
): Promise<ClientResponse> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/identity_providers`
  const response = await post<ApiResponse<ClientResponse>>(endpoint, data)

  return unwrap(response, 'connect identity provider')
}

/**
 * Disconnect an identity provider from a client by removing the relationship row.
 */
export async function removeClientIdentityProvider(
  clientId: string,
  connectionId: string,
): Promise<ClientResponse> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/identity_providers/${connectionId}`
  const response = await deleteRequest<ApiResponse<ClientResponse>>(endpoint)

  return unwrap(response, 'disconnect identity provider')
}

export interface UpdateClientIdentityProviderRequest {
  is_default?: boolean
  enabled?: boolean
  display_order?: number
  allow_token_exchange?: boolean
}

export async function updateClientIdentityProvider(
  clientId: string,
  connectionId: string,
  data: UpdateClientIdentityProviderRequest,
): Promise<ClientResponse> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/identity_providers/${connectionId}`
  const response = await put<ApiResponse<ClientResponse>>(endpoint, data)
  return unwrap(response, 'update identity provider connection')
}

/**
 * Update client status
 */
export async function updateClientStatus(clientId: string, data: UpdateClientStatusRequest): Promise<ClientResponse> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/status`
  const response = await put<ApiResponse<ClientResponse>>(endpoint, data)

  return unwrap(response, 'update client status')
}

/**
 * Rotate client secret by ID. The plaintext secret is returned exactly once.
 */
export async function rotateClientSecret(
  clientId: string,
  data: RotateClientSecretRequest = { grace_period_hours: 24 },
): Promise<RotateClientSecretResponse> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/rotate-secret`
  const response = await post<ApiResponse<RotateClientSecretResponse>>(endpoint, data)

  return unwrap(response, 'rotate client secret')
}

/**
 * Fetch client config by ID
 */
export async function fetchClientConfig(clientId: string): Promise<ClientConfig> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/config`
  const response = await get<ApiResponse<ClientConfig>>(endpoint)

  return unwrap(response, 'fetch client config')
}

/**
 * Fetch client URIs by client ID
 */
export async function fetchClientUris(clientId: string): Promise<ClientUrisResponse> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/uris`
  const response = await get<ApiResponse<ClientUrisResponse>>(endpoint)

  return unwrap(response, 'fetch client URIs')
}

/**
 * Create a new client URI
 */
export async function createClientUri(clientId: string, data: CreateClientUriRequest): Promise<ClientUri> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/uris`
  const response = await post<ApiResponse<ClientUri>>(endpoint, data)

  return unwrap(response, 'create client URI')
}

/**
 * Update an existing client URI
 */
export async function updateClientUri(clientId: string, clientUriId: string, data: UpdateClientUriRequest): Promise<ClientUri> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/uris/${clientUriId}`
  const response = await put<ApiResponse<ClientUri>>(endpoint, data)

  return unwrap(response, 'update client URI')
}

/**
 * Replace the client's URIs in one transactional write (one step-up).
 */
export async function replaceClientUris(clientId: string, data: ReplaceClientUrisRequest): Promise<ClientUrisResponse> {
  const response = await put<ApiResponse<ClientUrisResponse>>(`${API_ENDPOINTS.CLIENT}/${clientId}/uris`, data)

  return unwrap(response, 'save client URIs')
}

/**
 * Delete a client URI
 */
export async function deleteClientUri(clientId: string, clientUriId: string): Promise<void> {
  const endpoint = `${API_ENDPOINTS.CLIENT}/${clientId}/uris/${clientUriId}`
  const response = await deleteRequest<ApiResponse<void>>(endpoint)

  assertSuccess(response, 'delete client URI')
}

/**
 * Fetch client APIs by client ID
 */
export async function fetchClientApis(clientId: string): Promise<ClientApisResponse> {
  const response = await get<ApiResponse<ClientApisResponse>>(
    `${API_ENDPOINTS.CLIENT}/${clientId}/apis`
  )

  return unwrap(response, 'fetch client APIs')
}

/**
 * Add APIs to a client
 */
export async function addClientApis(clientId: string, data: AddClientApisRequest): Promise<void> {
  const response = await post<ApiResponse<void>>(
    `${API_ENDPOINTS.CLIENT}/${clientId}/apis`,
    data
  )

  assertSuccess(response, 'add APIs to client')
}

/**
 * Remove an API from a client
 */
export async function removeClientApi(clientId: string, apiId: string): Promise<void> {
  const response = await deleteRequest<ApiResponse<void>>(
    `${API_ENDPOINTS.CLIENT}/${clientId}/apis/${apiId}`
  )

  assertSuccess(response, 'remove API from client')
}

/**
 * Add permissions to a client API
 */
export async function addClientApiPermissions(
  clientId: string,
  apiId: string,
  data: AddClientApiPermissionsRequest
): Promise<void> {
  const response = await post<ApiResponse<void>>(
    `${API_ENDPOINTS.CLIENT}/${clientId}/apis/${apiId}/permissions`,
    data
  )

  assertSuccess(response, 'add permissions to client API')
}

/**
 * Remove a permission from a client API
 */
export async function removeClientApiPermission(
  clientId: string,
  apiId: string,
  permissionId: string
): Promise<void> {
  const response = await deleteRequest<ApiResponse<void>>(
    `${API_ENDPOINTS.CLIENT}/${clientId}/apis/${apiId}/permissions/${permissionId}`
  )

  assertSuccess(response, 'remove permission from client API')
}

/**
 * Fetch roles assigned to a client
 */
export async function fetchClientRoles(clientId: string): Promise<Role[]> {
  const response = await get<ApiResponse<Role[]>>(API_ENDPOINTS.CLIENT_ROLES(clientId))
  return unwrap(response, 'fetch client roles')
}

/**
 * Assign a role to a client
 */
export async function addClientRole(clientId: string, roleUuid: string): Promise<void> {
  const response = await post<ApiResponse<void>>(
    API_ENDPOINTS.CLIENT_ROLES(clientId),
    { role_id: roleUuid },
  )
  assertSuccess(response, 'add client role')
}

/**
 * Remove a role from a client
 */
export async function removeClientRole(clientId: string, roleUuid: string): Promise<void> {
  const response = await deleteRequest<ApiResponse<void>>(
    `${API_ENDPOINTS.CLIENT_ROLES(clientId)}/${roleUuid}`,
  )
  assertSuccess(response, 'remove client role')
}
