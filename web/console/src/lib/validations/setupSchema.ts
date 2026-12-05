/**
 * Setup Form Validation Schemas
 * Yup validation schemas for setup-related forms
 */

import * as yup from 'yup'
import { lazyT } from '@/i18n'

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
    .min(2, lazyT('validation.setup.tenantNameMin', { min: 2 }))
    .max(100, lazyT('validation.setup.tenantNameMax', { max: 100 }))
    .matches(
      /^[a-z0-9-]+$/,
      lazyT('validation.setup.tenantNamePattern')
    ),
  display_name: yup
    .string()
    .required(lazyT('validation.setup.displayNameRequired'))
    .min(2, lazyT('validation.setup.displayNameMin', { min: 2 }))
    .max(100, lazyT('validation.setup.displayNameMax', { max: 100 })),
})

// Setup Admin Form Schema
export const setupAdminSchema = yup.object({
  setup_token: setupToken,
  email: yup
    .string()
    .required(lazyT('validation.setup.emailRequired'))
    .email(lazyT('validation.setup.emailInvalid'))
    .max(255, lazyT('validation.setup.emailMax', { max: 255 })),
  password: yup
    .string()
    .required(lazyT('validation.setup.passwordRequired'))
    .min(8, lazyT('validation.setup.passwordMin', { min: 8 }))
    .max(128, lazyT('validation.setup.passwordMax', { max: 128 }))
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
