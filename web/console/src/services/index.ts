/**
 * Services Index
 * Central export point for all services
 */

// API Client and utilities
export {  get, post, put, deleteRequest, patch } from './api/client'

export type * from './api/types'

// Service-specific API types
export type * from './api/auth/types'
// `setup/types` shares `CreateProfileRequest`/`CreateProfileResponse` with
// `auth/types`; auth's definitions win, so re-export setup's remaining members
// explicitly to avoid the ambiguous-wildcard conflict.

// `tenants/types` shares `CreateTenantRequest` with `setup/types`; setup's
// definition wins, so re-export tenants' remaining members explicitly.

export type * from './api/services/types'
export type * from './api/api/types'
export type * from './api/policies/types'
export type * from './api/clients/types'

// Setup service functions
export {
  
  createAdmin,
  getSetupStatus,
  completeSetup,
  
  createTenantWithDefaults,
  setSetupToken,
  getSetupToken,
} from './api/setup'

// Authentication service functions
export {
  fetchAccount,
  validateAuthentication,
} from './api/auth'

// Service service functions
export {
  
  
  
  
  
  
  assignPolicyToService,
  removePolicyFromService
} from './api/services'

// API service functions


// Policy service functions
export {
  
  
  
  
  
  
  fetchServicesByPolicy
} from './api/policies'

// Client service functions


