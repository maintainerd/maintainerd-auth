import { randomBytes } from 'node:crypto'
import { type Page } from '@playwright/test'
import type { Operator } from '../../../lib/qa/operator'
import { showPermissionList } from '../apis/apis'

// Page helpers owned by the console Permissions lane (docs/qa/README.md: an
// area's helpers live in its folder, so lanes never edit shared files).

const hex = (n = 4) => randomBytes(n).toString('hex')

export interface SeededApi {
  id: string
  name: string
  displayName: string
  serviceId: string
}

/** A custom service and a custom API under it (permissions cannot be added to a system API). */
export async function seedApi(operator: Operator, label = 'qa-prm'): Promise<SeededApi> {
  const suffix = hex()
  const service = await operator.api<{ service_id: string }>('POST', '/api/v1/services', {
    name: `${label}-svc-${suffix}`,
    display_name: `QA service ${suffix}`,
    description: 'QA seeded service',
    version: 'v1',
    status: 'active',
  })
  const name = `${label}-api-${suffix}`
  const displayName = `QA API ${suffix}`
  const api = await operator.api<{ api_id: string }>('POST', '/api/v1/apis', {
    name,
    display_name: displayName,
    description: 'QA seeded API',
    status: 'active',
    service_id: service.service_id,
  })
  return { id: api.api_id, name, displayName, serviceId: service.service_id }
}

/** A permission name no other test uses: `qa<hex>:<action>`. */
export function permissionName(action = 'read'): string {
  return `qa${hex()}:${action}`
}

export interface ApiPermission {
  permission_id: string
  name: string
  description: string
  status: 'active' | 'inactive'
  is_system: boolean
  api?: { api_id: string; name: string; display_name: string }
}

export async function seedPermission(
  operator: Operator,
  api: { id: string },
  opts: { name?: string; description?: string; status?: 'active' | 'inactive' } = {},
): Promise<ApiPermission> {
  const name = opts.name ?? permissionName()
  const created = await operator.api<{ permission_id: string }>('POST', '/api/v1/permissions', {
    name,
    // the listing's search ANDs name and description (UIX-232), so the default description holds the name
    description: opts.description ?? name,
    status: opts.status ?? 'active',
    api_id: api.id,
  })
  return getPermission(operator, created.permission_id)
}

export async function getPermission(operator: Operator, id: string): Promise<ApiPermission> {
  return operator.api<ApiPermission>('GET', `/api/v1/permissions/${id}`)
}

/** Permissions whose name contains `name`. */
export async function findPermissions(operator: Operator, name: string): Promise<ApiPermission[]> {
  const res = await operator.api<{ rows: ApiPermission[] }>('GET', `/api/v1/permissions?page=1&limit=100&name=${encodeURIComponent(name)}`)
  return res.rows
}

/** The page of an API, which holds its permissions: they live under their API only (UIX-376). */
export async function openPermissionsOf(page: Page, api: { id: string }): Promise<void> {
  await page.goto(`/apis/${api.id}`)
  await showPermissionList(page)
}

type Raw = { id: string; name: string }

/** A custom API created inside another tenant, by the root operator's cross-tenant routes. */
export async function foreignApi(operator: Operator, tenantId: string): Promise<Raw> {
  const suffix = hex()
  const service = await operator.api<{ service_id: string }>('POST', `/api/v1/admin/tenants/${tenantId}/services`, {
    name: `qa-fsvc-${suffix}`,
    display_name: `Foreign service ${suffix}`,
    description: 'other tenant',
    version: 'v1',
    status: 'active',
  })
  const name = `qa-fapi-${suffix}`
  const api = await operator.api<{ api_id: string }>('POST', `/api/v1/admin/tenants/${tenantId}/apis`, {
    name,
    display_name: `Foreign API ${suffix}`,
    description: 'other tenant',
    status: 'active',
    service_id: service.service_id,
  })
  return { id: api.api_id, name }
}

/** A custom permission inside another tenant. */
export async function foreignPermission(operator: Operator, tenantId: string, apiId: string, name = permissionName()): Promise<Raw> {
  const created = await operator.api<{ permission_id: string }>('POST', `/api/v1/admin/tenants/${tenantId}/permissions`, {
    name,
    description: 'other tenant',
    status: 'active',
    api_id: apiId,
  })
  return { id: created.permission_id, name }
}
