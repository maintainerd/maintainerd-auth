/**
 * Validation Schemas Index
 * Central export point for all validation schemas
 */

// Setup schemas
export {
  setupTenantSchema,
  setupAdminSchema,
  
  
  type SetupTenantFormData,
  type SetupAdminFormData,
  
  
} from './setupSchema'

// Auth schemas
// (removed) login/register/forgot/reset schemas — credential auth now lives in
// the hosted identity app; the console authenticates via OAuth.

// Service schemas
export {
  serviceSchema,
  type ServiceFormData
} from './serviceSchema'

// API schemas
export {
  apiSchema,
  type ApiFormData
} from './apiSchema'

// Permission schemas
export {
  permissionSchema,
  permissionWithApiSchema,
  
  
  type PermissionFormData,
  type PermissionWithApiFormData
} from './permissionSchema'

// Policy schemas
export {
  policySchema,
  type PolicyFormData,
} from './policySchema'

// Identity Provider schemas
export {
  identityProviderSchema,
  type IdentityProviderFormData
} from './identityProviderSchema'

// Client schemas
export {
  clientSchema,
  optionalSeconds,
  
  
  authMethodRequiresSecret,
  
  
  
  
  
  
  
  type ClientFormData,
  
  
  
} from './clientSchema'

// Workload identity federation schemas


// Role schemas
export {
  roleSchema,
  type RoleFormData
} from './roleSchema'

// Branding schemas
export {
  brandingSchema,
  loginPageCopyDraft,
  type BrandingFormData,
} from './brandingSchema'

// User schemas
export {
  
  buildUserSchema,
} from './userSchema'

// User Profile schemas
export {
  userProfileSchema,
  
} from './userProfileSchema'

// Tenant schemas
export {
  createTenantSchema,
  
  type CreateTenantFormData
} from './tenantSchema'

// Registration Flow schemas
export {
  registrationFlowSchema,
  type RegistrationFlowFormData
} from './registrationFlowSchema'

// Password Policies schemas
export {
  PASSWORD_POLICY_DEFAULTS,
  PASSWORD_POLICY_LIMITS,
  passwordPoliciesSchema,
  type PasswordPoliciesFormData
} from './passwordPoliciesSchema'

// Session Settings schemas
export {
  sessionSettingsSchema,
  type SessionSettingsFormData
} from './sessionSettingsSchema'

// Token Config schemas
export {
  tokenConfigSchema,
  type TokenConfigFormData
} from './tokenConfigSchema'

// MFA Config schemas
export {
  mfaConfigSchema,
  MFA_LIMITS,
  type MfaConfigFormData
} from './mfaConfigSchema'

// Lockout Config schemas
export {
  lockoutConfigSchema,
  type LockoutConfigFormData
} from './lockoutConfigSchema'

// Registration Config schemas
export {
  registrationConfigSchema,
  type RegistrationConfigFormData
} from './registrationConfigSchema'

// Threat Detection Settings schemas
export {
  threatDetectionSettingsSchema,
  type ThreatDetectionSettingsFormData
} from './threatDetectionSettingsSchema'

// Webhook schemas
export {
  webhookSchema,
  type WebhookFormData
} from './webhookSchema'

// Tenant settings schemas
export { rateLimitConfigSchema, type RateLimitConfigFormData } from './rateLimitConfigSchema'
export { auditConfigSchema, type AuditConfigFormData } from './auditConfigSchema'
export { maintenanceConfigSchema, type MaintenanceConfigFormData } from './maintenanceConfigSchema'
