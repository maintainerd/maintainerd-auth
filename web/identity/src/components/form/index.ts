/**
 * Form Components Export Index
 * Central export point for all reusable form components
 */

// The shared field scaffold. Build new field components on this rather than
// re-implementing label/description/error/aria markup.


export { FormInputField, type FormInputFieldProps } from '@maintainerd/auth-platform/components/form/FormInputField'
export { FormPasswordField, type FormPasswordFieldProps } from './FormPasswordField'
export { FormConsentCheckbox,  } from './FormConsentCheckbox'
export { PasswordRequirements,  } from './PasswordRequirements'

export { FormSelectField,  type SelectOption } from '@maintainerd/auth-platform/components/form/FormSelectField'
export { default as FormSubmitButton } from '@maintainerd/auth-platform/components/form/FormSubmitButton'

export { applyServerErrors,   } from '@maintainerd/auth-platform/form/serverErrors'
