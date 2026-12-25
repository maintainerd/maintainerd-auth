/**
 * Service Form Validation Schema
 *
 * Mirrors the backend rules in `internal/iam/validation_service.go` and the column
 * widths in migration 006. Every bound here previously disagreed with the server,
 * so the form accepted values that came back as a 422 (and rejected one the server
 * allows).
 */

import * as yup from 'yup'
import { lazyT } from '@/i18n'
import { minChars, maxChars } from './stringLength'

/** Backend limits: validation_service.go + migration 006 column widths. */
export const SERVICE_LIMITS = {
  nameMin: 3,
  nameMax: 50,
  displayNameMin: 3,
  displayNameMax: 100,
  descriptionMax: 255,
  versionMax: 20,
} as const

export const SERVICE_STATUSES = ['active', 'maintenance', 'deprecated', 'inactive'] as const

// Service Form Schema
export const serviceSchema = yup.object({
  name: yup
    .string()
    .required(lazyT('validation.service.nameRequired'))
    .test(minChars(SERVICE_LIMITS.nameMin, lazyT('validation.service.nameMin', { min: SERVICE_LIMITS.nameMin })))
    .test(maxChars(SERVICE_LIMITS.nameMax, lazyT('validation.service.nameMax', { max: SERVICE_LIMITS.nameMax })))
    .matches(
      /^[a-z0-9-]+$/,
      lazyT('validation.service.namePattern')
    ),
  displayName: yup
    .string()
    // Trim first: a display name of blanks is empty (TEN-028).
    .trim()
    .required(lazyT('validation.service.displayNameRequired'))
    .test(minChars(
      SERVICE_LIMITS.displayNameMin,
      lazyT('validation.service.displayNameMin', { min: SERVICE_LIMITS.displayNameMin }),
    ))
    .test(maxChars(
      SERVICE_LIMITS.displayNameMax,
      lazyT('validation.service.displayNameMax', { max: SERVICE_LIMITS.displayNameMax }),
    )),
  // Optional, matching the backend (Length(0, 255)) and the NOT NULL DEFAULT ''
  // column. The form used to require 10+ characters, blocking a create the server
  // would have accepted.
  description: yup
    .string()
    .default('')
    .test(maxChars(
      SERVICE_LIMITS.descriptionMax,
      lazyT('validation.service.descriptionMax', { max: SERVICE_LIMITS.descriptionMax }),
    )),
  // The column is VARCHAR(20); the form allowed 50, so a longer value reached
  // Postgres as a truncation error and surfaced as a 500.
  version: yup
    .string()
    .required(lazyT('validation.service.versionRequired'))
    .test(maxChars(SERVICE_LIMITS.versionMax, lazyT('validation.service.versionMax', { max: SERVICE_LIMITS.versionMax }))),
  status: yup
    .string()
    .oneOf(SERVICE_STATUSES, lazyT('validation.service.statusInvalid'))
    .required(lazyT('validation.service.statusRequired'))
})

export type ServiceFormData = yup.InferType<typeof serviceSchema>
