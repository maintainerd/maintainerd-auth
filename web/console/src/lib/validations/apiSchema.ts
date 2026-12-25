/**
 * API Form Validation Schema
 * Yup validation schema for API-related forms
 */

import * as yup from 'yup'
import { lazyT } from '@/i18n'
import { minChars, maxChars } from './stringLength'

// Lengths mirror the server rules in APICreateRequestDTO/APIUpdateRequestDTO
// (internal/iam/validation_api.go). They were 2-100 with a required 10-500
// description, so a valid 2-character name was accepted here and then rejected
// by the API, while a blank description was blocked here even though the server
// allows one.
export const API_LIMITS = {
  nameMin: 3,
  nameMax: 50,
  displayNameMin: 3,
  displayNameMax: 50,
  descriptionMax: 200,
} as const

/**
 * Mirrors validateAPIIdentifier (internal/iam/validation_api.go, ECO-017): an
 * absolute https:// URI or a urn:, no fragment, no surrounding spaces. Empty
 * means "generate one".
 */
export function isApiIdentifier(value: string): boolean {
  if (value === "") return true
  if (value.trim() !== value || value.includes("#")) return false
  try {
    const url = new URL(value)
    if (url.protocol === "https:") return url.host !== ""
    return url.protocol === "urn:" && url.pathname !== ""
  } catch {
    return false
  }
}

// API Form Schema
export const apiSchema = yup.object({
  name: yup
    .string()
    .required(lazyT('validation.api.nameRequired'))
    .test(minChars(API_LIMITS.nameMin, lazyT('validation.api.nameMin', { min: API_LIMITS.nameMin })))
    .test(maxChars(API_LIMITS.nameMax, lazyT('validation.api.nameMax', { max: API_LIMITS.nameMax })))
    // Client-only rule with no server counterpart: the field is a FormSlugField
    // that sanitizes keystrokes and pastes down to this alphabet, so the pattern
    // can only ever fire on a value the input itself would not have produced.
    .matches(
      /^[a-z0-9-]+$/,
      lazyT('validation.api.namePattern')
    ),
  displayName: yup
    .string()
    .required(lazyT('validation.api.displayNameRequired'))
    .test(minChars(API_LIMITS.displayNameMin, lazyT('validation.api.displayNameMin', { min: API_LIMITS.displayNameMin })))
    .test(maxChars(API_LIMITS.displayNameMax, lazyT('validation.api.displayNameMax', { max: API_LIMITS.displayNameMax }))),
  // Optional server-side (`validation.Length(0, 200)` with no Required rule), so
  // requiring it here blocked a submission the API would have accepted.
  description: yup
    .string()
    .defined()
    .test(maxChars(API_LIMITS.descriptionMax, lazyT('validation.api.descriptionMax', { max: API_LIMITS.descriptionMax })))
    .default(''),
  status: yup
    .string()
    .oneOf(['active', 'inactive'], lazyT('validation.api.statusInvalid'))
    .required(lazyT('validation.api.statusRequired')),
  // Required only: the value comes from a select of real services, and yup's
  // .uuid() enforces the RFC 4122 version/variant nibbles, which would reject
  // legitimate UUIDs the server accepts (the backend uses a plain is.UUID check).
  serviceId: yup
    .string()
    .required(lazyT('validation.api.serviceIdRequired')),
  // The API's audience (RFC 8707 resource). Set once at creation; the server
  // generates a URN when it is left empty.
  identifier: yup
    .string()
    .defined()
    .default('')
    .test(maxChars(255, lazyT('validation.api.identifierMax', { max: 255 })))
    .test('api-identifier', lazyT('validation.api.identifierInvalid'), (v) => isApiIdentifier(v ?? '')),
})

export type ApiFormData = yup.InferType<typeof apiSchema>
