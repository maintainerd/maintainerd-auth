/**
 * Setup Form Validation Schemas
 * Yup validation schemas for setup-related forms
 */

import * as yup from 'yup'
import { lazyT } from '@/i18n'
import { minChars, maxChars } from './stringLength'
import { RESERVED_TENANT_SLUGS, TENANT_SLUG_PATTERN } from './tenantSchema'

// The instance's SETUP_BOOTSTRAP_TOKEN; required when the form's context says
// the server asks for one (`useForm({ context: { tokenRequired } })`).
const setupToken = yup
  .string()
  .default('')
  .when('$tokenRequired', {
    is: true,
    then: (s) => s.trim().required(lazyT('validation.setup.setupTokenRequired')),
  })

// Setup Tenant Form Schema
export const setupTenantSchema = yup.object({
  setup_token: setupToken,
  name: yup
    .string()
    .required(lazyT('validation.setup.tenantNameRequired'))
    // CreateTenantRequestDTO (internal/setup/validation_setup.go): 3 to 63
    // characters, a DNS-safe slug, and not a reserved name (UIX-260).
    .test(minChars(3, lazyT('validation.setup.tenantNameMin', { min: 3 })))
    .test(maxChars(63, lazyT('validation.setup.tenantNameMax', { max: 63 })))
    .matches(
      /^[a-z0-9-]+$/,
      lazyT('validation.setup.tenantNamePattern')
    )
    .matches(TENANT_SLUG_PATTERN, lazyT('validation.setup.tenantNameEdges'))
    .notOneOf(RESERVED_TENANT_SLUGS as unknown as string[], lazyT('validation.tenant.nameReserved')),
  display_name: yup
    .string()
    .required(lazyT('validation.setup.displayNameRequired'))
    .test(minChars(2, lazyT('validation.setup.displayNameMin', { min: 2 })))
    .test(maxChars(100, lazyT('validation.setup.displayNameMax', { max: 100 }))),
})

// Setup Admin Form Schema
export const setupAdminSchema = yup.object({
  setup_token: setupToken,
  email: yup
    .string()
    .required(lazyT('validation.setup.emailRequired'))
    .email(lazyT('validation.setup.emailInvalid'))
    // CreateAdminRequestDTO: the email and the password stop at 100 (UIX-260).
    .test(maxChars(100, lazyT('validation.setup.emailMax', { max: 100 }))),
  password: yup
    .string()
    .required(lazyT('validation.setup.passwordRequired'))
    .test(minChars(8, lazyT('validation.setup.passwordMin', { min: 8 })))
    .test(maxChars(100, lazyT('validation.setup.passwordMax', { max: 100 })))
    .matches(
      /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)(?=.*[@$!%*?&])[A-Za-z\d@$!%*?&]/,
      lazyT('validation.setup.passwordPattern')
    ),
  confirmPassword: yup
    .string()
    .required(lazyT('validation.setup.confirmPasswordRequired'))
    .oneOf([yup.ref('password')], lazyT('validation.setup.confirmPasswordMatch'))
})

// Type inference from schemas
export type SetupTenantFormData = yup.InferType<typeof setupTenantSchema>
export type SetupAdminFormData = yup.InferType<typeof setupAdminSchema>
