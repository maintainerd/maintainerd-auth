/**
 * Tenant Reducers
 * Exports the tenant reducer and actions
 */

export { default as tenantReducer } from './slice'
export { tenantUnavailable } from './slice'
export { bootstrapTenantAsync, detectSetupAsync } from './actions'
export type { TenantState, TenantSurface } from './types'
