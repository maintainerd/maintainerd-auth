/**
 * Setup Form Validation Schemas
 * Yup validation schemas for setup-related forms
 */

import * as yup from 'yup'

// The instance's SETUP_BOOTSTRAP_TOKEN; required when the form's context says
// the server asks for one (`useForm({ context: { tokenRequired } })`).
const setupToken = yup
  .string()
  .default('')
  .when('$tokenRequired', {
    is: true,
    then: (s) => s.trim().required('Setup token is required'),
  })

// Setup Tenant Form Schema
export const setupTenantSchema = yup.object({
  setup_token: setupToken,
  name: yup
    .string()
    .required('Tenant name is required')
    .min(2, 'Tenant name must be at least 2 characters')
    .max(100, 'Tenant name must not exceed 100 characters')
    .matches(
      /^[a-z0-9-]+$/,
      'Tenant name can only contain lowercase letters, numbers, and hyphens'
    ),
  display_name: yup
    .string()
    .required('Display name is required')
    .min(2, 'Display name must be at least 2 characters')
    .max(100, 'Display name must not exceed 100 characters'),
})

// Setup Admin Form Schema
export const setupAdminSchema = yup.object({
  setup_token: setupToken,
  email: yup
    .string()
    .required('Email is required')
    .email('Please enter a valid email address')
    .max(255, 'Email must not exceed 255 characters'),
  password: yup
    .string()
    .required('Password is required')
    .min(8, 'Password must be at least 8 characters')
    .max(128, 'Password must not exceed 128 characters')
    .matches(
      /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)(?=.*[@$!%*?&])[A-Za-z\d@$!%*?&]/,
      'Password must contain at least one uppercase letter, one lowercase letter, one number, and one special character'
    ),
  confirmPassword: yup
    .string()
    .required('Please confirm your password')
    .oneOf([yup.ref('password')], 'Passwords must match')
})

// Type inference from schemas
export type SetupTenantFormData = yup.InferType<typeof setupTenantSchema>
export type SetupAdminFormData = yup.InferType<typeof setupAdminSchema>
